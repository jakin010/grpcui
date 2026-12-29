// Command grpcui starts a simple web server that provides a web form for making gRPC requests.
// Command line parameters control how grpcui connects to the gRPC backend which actually services
// the requests. It can use a supplied descriptor file, proto source files, or service reflection
// for discovering the schema to expose.
package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fullstorydev/grpcurl"
	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/grpcreflect"
	"github.com/pkg/browser"
	"golang.org/x/term"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials"
	insecurecreds "google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/grpclog"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"

	// Register gzip compressor so compressed responses will work
	_ "google.golang.org/grpc/encoding/gzip"
	// Register xds so xds and xds-experimental resolver schemes work
	_ "google.golang.org/grpc/xds"

	"github.com/fullstorydev/grpcui/internal"
	"github.com/fullstorydev/grpcui/internal/upload"
	"github.com/fullstorydev/grpcui/mcpserver"
	"github.com/fullstorydev/grpcui/standalone"
	"github.com/fullstorydev/grpcui/storage"
)

var version = "dev build <no version set>"

var (
	grpcCurlFlags = []string{
		"key",
		"cert",
		"cacert",
		"plaintext",
		"insecure",
	}
)

var (
	exit = os.Exit

	isUnixSocket func() bool // nil when run on non-unix platform

	flags = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

	help = flags.Bool("help", false, prettify(`
		Print usage instructions and exit.`))
	printVersion = flags.Bool("version", false, prettify(`
		Print version.`))
	healthcheck = flags.Bool("healthcheck", false, prettify(`
		Check whether the web UI of a running grpcui answers, and exit with
		status 0 if it does or 1 if not. It doesn't say whether the gRPC server
		is up. The address is taken from -bind, -port and -base-path. Without a
		-port, those of the grpcui process that is running are used, which only
		works on Linux and is meant for containers.`))
	plaintext = flags.Bool("plaintext", false, prettify(`
		Use plain-text HTTP/2 when connecting to server (no TLS).`))
	insecure = flags.Bool("insecure", false, prettify(`
		Skip server certificate and domain verification. (NOT SECURE!) Not
		valid with -plaintext option.`))
	cacert = flags.String("cacert", "", prettify(`
		File containing trusted root certificates for verifying the server.
		Ignored if -insecure is specified.`))
	cert = flags.String("cert", "", prettify(`
		File containing client certificate (public key), to present to the
		server. Not valid with -plaintext option. Must also provide -key option.`))
	key = flags.String("key", "", prettify(`
		File containing client private key, to present to the server. Not valid
		with -plaintext option. Must also provide -cert option.`))
	protoset      multiString
	protoFiles    multiString
	importPaths   multiString
	addlHeaders   multiString
	rpcHeaders    multiString
	reflHeaders   multiString
	prsvHeaders   multiString
	defHeaders    multiString
	expandHeaders = flags.Bool("expand-headers", false, prettify(`
		If set, headers may use '${NAME}' syntax to reference environment
		variables. These will be expanded to the actual environment variable
		value before sending to the server. For example, if there is an
		environment variable defined like FOO=bar, then a header of
		'key: ${FOO}' would expand to 'key: bar'. This applies to -H,
		-rpc-header, -reflect-header, and -default-header options. No other
		expansion/escaping is performed. This can be used to supply
		credentials/secrets without having to put them in command-line arguments.`))
	authority = flags.String("authority", "", prettify(`
		The authoritative name of the remote server. This value is passed as the
		value of the ":authority" pseudo-header in the HTTP/2 protocol. When TLS
		is used, this will also be used as the server name when verifying the
		server's certificate. It defaults to the address that is provided in the
		positional arguments.`))
	connectTimeout = flags.Float64("connect-timeout", 0, prettify(`
		The maximum time, in seconds, to wait for connection to be established.
		Defaults to 10 seconds. At start up, unless -require-server is set,
		grpcui waits at most 3 seconds by default before starting without the
		server.`))
	connectFailFast = flags.Bool("connect-fail-fast", true, prettify(`
		If true, non-temporary errors (such as "connection refused") end the
		initial connection attempt at once. If false, grpcui keeps trying until
		-connect-timeout passes. Either way, when the attempt fails grpcui
		starts without the server (unless -require-server is set) and keeps
		checking whether it has come up (see -poll-interval-down).`))
	requireServer = flags.Bool("require-server", false, prettify(`
		If true, grpcui exits when it can't connect to the server at start up.
		Otherwise (the default) the web UI starts anyway, shows that the server
		is down, and loads the schema once the server comes up.`))
	pollUp = flags.Float64("poll-interval-up", 30, prettify(`
		While the server is up, how often, in seconds, grpcui checks that it
		still is. Use 0 to stop checking once it's up (the schema can still be
		reloaded from the web UI).`))
	pollDown = flags.Float64("poll-interval-down", 2, prettify(`
		While the server is down, how often, in seconds, grpcui checks whether
		it has come up. When it does, grpcui loads its schema again and the web
		UI shows it. Use 0 to stop checking (the schema can still be reloaded
		from the web UI).`))
	keepaliveTime = flags.Float64("keepalive-time", 0, prettify(`
		If present, the maximum idle time in seconds, after which a keepalive
		probe is sent. If the connection remains idle and no keepalive response
		is received for this same period then the connection is closed and the
		operation fails.`))
	maxTime = flags.Float64("max-time", 0, prettify(`
		The maximum total time a single RPC invocation is allowed to take, in
		seconds.`))
	maxMsgSz = flags.Int("max-msg-sz", 0, prettify(`
		The maximum encoded size of a message that grpcui will accept. If not
		specified, defaults to 4mb.`))
	emitDefaults = flags.Bool("emit-defaults", true, prettify(`
		Emit default values for JSON-encoded responses.`))
	debug   optionalBoolFlag
	verbose = flags.Bool("v", false, prettify(`
		Enable verbose output.`))
	veryVerbose = flags.Bool("vv", false, prettify(`
		Enable *very* verbose output.`))
	veryVeryVerbose = flags.Bool("vvv", false, prettify(`
		Enable the most verbose output, which includes traces of all HTTP
		requests and responses.`))
	serverName = flags.String("servername", "", prettify(`
		Override server name when validating TLS certificate. This flag is
		ignored if -plaintext or -insecure is used.
		NOTE: Prefer -authority. This flag may be removed in the future. It is
		an error to use both -authority and -servername (though this will be
		permitted if they are both set to the same value, to increase backwards
		compatibility with earlier releases that allowed both to be set).`))
	openBrowser = flags.Bool("open-browser", false, prettify(`
		When true, grpcui will try to open a browser pointed at the UI's URL.
		This defaults to true when grpcui is used in an interactive mode; e.g.
		when the tool detects that stdin is a terminal/tty. Otherwise, this
		defaults to false.`))
	examplesFile = flags.String("examples", "", prettify(`
		Load examples from the given JSON file. The examples are shown in the UI
		which lets users pick pre-defined RPC and request data, like a recipe.
		This can be templates for common requests or could even represent a test
		suite as a sequence of RPCs. This is similar to the "collections" feature
		in postman. The format of this file is the same as the files the web
		UI exports from its saved requests and from its history.`))
	dbPath = flags.String("db", defaultDBPath(), prettify(`
		The SQLite database file in which the web UI keeps its request history
		and saved requests (named request bodies for each method, which can be
		exported and imported to share them). The file and its folder are
		created if needed, and several grpcui processes can share it. The
		database is only used by default when the web UI is only reachable from
		this machine (-bind is a loopback address). Otherwise anyone who can
		reach the web UI could read it, so the web UI keeps history and saved
		requests in each browser's local storage unless -db is given
		explicitly. Use -db="" to never use a database.`))
	reflection = optionalBoolFlag{val: true}

	port = flags.Int("port", 0, prettify(`
		The port on which the web UI is exposed.`))
	bind = flags.String("bind", "127.0.0.1", prettify(`
		The address on which the web UI is exposed. When it is a loopback
		address (the default), the web UI is only reachable from this machine.
		For any other address, the -db database is not used unless given
		explicitly. See -allow-host for the names the web UI answers to.`))
	publicURL = flags.String("public-url", "", prettify(`
		The address at which you open the web UI, if that isn't the one it
		listens on: because of a reverse proxy, a port forward or a container's
		published port. It is used in messages, and its host name is allowed
		as if given with -allow-host. Example: "http://localhost:9000/".`))
	mcpEnabled = flags.Bool("mcp", false, prettify(`
		Serve an MCP server at /mcp (under -base-path), so that an AI assistant
		can call methods. The web UI asks you before it does, unless you use
		-mcp-allow-all. This needs a
		database (see -db).`))
	mcpTokenFile = flags.String("mcp-token-file", "", prettify(`
		The name of a file with a token of at least 32 characters, which MCP
		clients must send in an "Authorization: Bearer" header. It only
		protects /mcp, not the web UI. It is required with -mcp unless -bind
		is a loopback address.`))
	mcpApprovalTimeout = flags.Float64("mcp-approval-timeout", 120, prettify(`
		The maximum time, in seconds, that a call from an AI assistant waits for
		you to allow it. From 5 to 3600.`))
	mcpAllowAll = flags.Bool("mcp-allow-all", false, prettify(`
		Send every call from an AI assistant right away, without asking you,
		and let it see the values in the answers. That includes methods that
		change or delete data, so only use this with a server for development
		or testing. Use -service or -method to limit which methods the
		assistant can call.`))
	mcpFiles = flags.String("mcp-files", "", prettify(`
		A folder with files that an AI assistant may use in flows that upload
		one, without asking you about each. You are asked about files that are
		not in it. With -mcp-allow-all it can't use any others.`))
	basePath = flags.String("base-path", "/", prettify(`
		The path on which the web UI is exposed.
		Defaults to slash ("/"), which is the root of the server.
		Example: "/debug/grpcui".`))
	allowHosts  multiString
	uploadHosts multiString
	services    multiString
	methods     multiString

	extraJS     multiString
	extraCSS    multiString
	otherAssets multiString
)

func init() {
	flags.Var(&addlHeaders, "H", prettify(`
		Additional headers in 'name: value' format. May specify more than one
		via multiple flags. These headers will also be included in reflection
		requests to a server. These headers are not shown in the gRPC UI form.
		If the user enters conflicting metadata, the user-entered value will be
		ignored and only the values present on the command-line will be used.`))
	flags.Var(&rpcHeaders, "rpc-header", prettify(`
		Additional RPC headers in 'name: value' format. May specify more than
		one via multiple flags. These headers will *only* be used when invoking
		the requested RPC method. They are excluded from reflection requests.
		These headers are not shown in the gRPC UI form. If the user enters
		conflicting metadata, the user-entered value will be ignored and only
		the values present on the command-line will be used.`))
	flags.Var(&reflHeaders, "reflect-header", prettify(`
		Additional reflection headers in 'name: value' format. May specify more
		than one via multiple flags. These headers will only be used during
		reflection requests and will be excluded when invoking the requested RPC
		method.`))
	flags.Var(&prsvHeaders, "preserve-header", prettify(`
		Header names (no values) for request headers that should be preserved
		when making requests to the gRPC server. May specify more than one via
		multiple flags. In addition to the headers given in -H and -rpc-header
		flags and metadata defined in the gRPC UI form, the gRPC server will also
		get any of the named headers that the gRPC UI web server receives as HTTP
		request headers. This can be useful if gRPC UI is behind an
		authenticating proxy, for example, that adds JWTs to HTTP requests.
		Having gRPC UI preserve these headers means that the JWTs will also be
		sent to backend gRPC servers. These headers are only sent when RPCs are
		invoked and are not included for reflection requests.`))
	flags.Var(&defHeaders, "default-header", prettify(`
		Additional headers to add to metadata in the gRPCui web form. Each value
		should be in 'name: value' format. May specify more than one via multiple
		flags. These headers are just defaults in the UI and maybe changed or
		removed by the user that is interacting with the form.`))
	flags.Var(&protoset, "protoset", prettify(`
		The name of a file containing an encoded FileDescriptorSet. This file's
		contents will be used to determine the RPC schema instead of querying
		for it from the remote server via the gRPC reflection API. May specify
		more than one via multiple -protoset flags. It is an error to use both
		-protoset and -proto flags.`))
	flags.Var(&protoFiles, "proto", prettify(`
		The name of a proto source file. Source files given will be used to
		determine the RPC schema instead of querying for it from the remote
		server via the gRPC reflection API. May specify more than one via
		multiple -proto flags. Imports will be resolved using the given
		-import-path flags. Multiple proto files can be specified by specifying
		multiple -proto flags. It is an error to use both -protoset and -proto
		flags.`))
	flags.Var(&importPaths, "import-path", prettify(`
		The path to a directory from which proto sources can be imported,
		for use with -proto flags. Multiple import paths can be configured by
		specifying multiple -import-path flags. Paths will be searched in the
		order given. If no import paths are given, all files (including all
		imports) must be provided as -proto flags, and grpcui will attempt to
		resolve all import statements from the set of file names given.`))
	flags.Var(&uploadHosts, "upload-host", prettify(`
		A host that flows may upload files to, such as "storage.example.com",
		"localhost:9000" or "*.example.com". May be given several times.
		Uploads go through grpcui, so whoever can open the web UI can reach
		these hosts. "*" allows any host, and is the default if the web UI is
		only for this computer: -bind is a loopback address, and -public-url and
		-allow-host give no other name. Otherwise, uploads are off. "none" turns
		them off.
		You are asked before a file goes to a host that is only allowed by
		"*".`))
	flags.Var(&allowHosts, "allow-host", prettify(`
		A host name (without a port) that the web UI also answers to. Without
		this flag, it only answers requests whose Host header is localhost or an
		IP address: a loopback one if -bind is a loopback address, otherwise any.
		This protects it against DNS rebinding, where another website gets
		access to it through a host name of its own. Use this when you open the
		web UI under another name, for example through a reverse proxy:
		-allow-host grpcui.local. Names are not case-sensitive. May specify more
		than one via multiple -allow-host flags.`))
	flags.Var(&services, "service", prettify(`
		The services to expose through the web UI. If no -service and no -method
		flags are given, the web UI will expose *all* services and methods found
		(either via server reflection or in the given proto source or protoset
		files). If present, the methods exposed in the web UI include all
		methods for services named in a -service flag plus all methods named in
		a -method flag. Service names must be fully-qualified.`))
	flags.Var(&methods, "method", prettify(`
		The methods to expose through the web UI. If no -service and no -method
		flags are given, the web UI will expose *all* services and methods found
		(either via server reflection or in the given proto source or protoset
		files). If present, the methods exposed in the web UI include all
		methods for services named in a -service flag plus all methods named in
		a -method flag. Method names must be fully-qualified and may either use
		a dot (".") or a slash ("/") to separate the fully-qualified service
		name from the method's name.`))
	flags.Var(&debug, "debug-client", prettify(`
		When true, the client JS code in the gRPCui web form will log extra
		debug info to the console.`))
	flags.Var(&reflection, "use-reflection", prettify(`
		When true, server reflection will be used to determine the RPC schema.
		Defaults to true unless a -proto or -protoset option is provided. If
		-use-reflection is used in combination with a -proto or -protoset flag,
		the provided descriptor sources will be used in addition to server
		reflection to resolve messages and extensions.`))
	flags.Var(&extraJS, "extra-js", prettify(`
		Indicates the name of a JavaScript file to load from the web form. This
		allows injecting custom behavior into the page. Multiple files can be
		added by specifying multiple -extra-js flags.`))
	flags.Var(&extraCSS, "extra-css", prettify(`
		Indicates the name of a CSS file to load from the web form. This allows
		injecting custom styles into the page, to customize the look. Multiple
		files can be added by specifying multiple -extra-css flags.`))
	flags.Var(&otherAssets, "also-serve", prettify(`
		Indicates the name of an additional file or folder that the gRPC UI web
		server can serve. This can be useful for serving other assets, like
		images, when a custom CSS is used via -extra-css flags. Multiple assets
		can be added to the server by specifying multiple -also-serve flags. The
		named file will be available at a URI of "/s/<base-name>", where
		<base-name> is the name of the file, excluding its path. If the given
		name is a folder, the folder's contents are available at URIs that are
		under "/s/<base-name>/". It is an error to specify multiple files or
		folders that have the same base name.`))
}

type multiString []string

func (s *multiString) String() string {
	return strings.Join(*s, ",")
}

func (s *multiString) Set(value string) error {
	*s = append(*s, value)
	return nil
}

type optionalBoolFlag struct {
	set, val bool
}

func (f *optionalBoolFlag) String() string {
	if !f.set {
		return "unset"
	}
	return strconv.FormatBool(f.val)
}

func (f *optionalBoolFlag) Set(s string) error {
	v, err := strconv.ParseBool(s)
	if err != nil {
		return err
	}
	f.set = true
	f.val = v
	return nil
}

func (f *optionalBoolFlag) IsBoolFlag() bool {
	return true
}

// Uses a file source as a fallback for resolving symbols and extensions, but
// only uses the reflection source for listing services
type compositeSource struct {
	reflection grpcurl.DescriptorSource
	file       grpcurl.DescriptorSource
}

func (cs compositeSource) ListServices() ([]string, error) {
	return cs.reflection.ListServices()
}

func (cs compositeSource) FindSymbol(fullyQualifiedName string) (desc.Descriptor, error) {
	d, err := cs.reflection.FindSymbol(fullyQualifiedName)
	if err == nil {
		return d, nil
	}
	return cs.file.FindSymbol(fullyQualifiedName)
}

func (cs compositeSource) AllExtensionsForType(typeName string) ([]*desc.FieldDescriptor, error) {
	exts, err := cs.reflection.AllExtensionsForType(typeName)
	if err != nil {
		// On error fall back to file source
		return cs.file.AllExtensionsForType(typeName)
	}
	// Track the tag numbers from the reflection source
	tags := make(map[int32]bool)
	for _, ext := range exts {
		tags[ext.GetNumber()] = true
	}
	fileExts, err := cs.file.AllExtensionsForType(typeName)
	if err != nil {
		return exts, nil
	}
	for _, ext := range fileExts {
		// Prioritize extensions found via reflection
		if !tags[ext.GetNumber()] {
			exts = append(exts, ext)
		}
	}
	return exts, nil
}

func main() {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		*openBrowser = true
	}

	flags.Usage = usage
	flags.Parse(os.Args[1:])

	var gRPCOptions []string
	for _, flagName := range grpcCurlFlags {
		f := flags.Lookup(flagName)
		if f.Value.String() != f.DefValue {
			if getter, ok := f.Value.(flag.Getter); ok && getter.Get() == true {
				gRPCOptions = append(gRPCOptions, fmt.Sprintf("-%s", f.Name))
			} else {
				gRPCOptions = append(gRPCOptions, fmt.Sprintf("-%s=%s", f.Name, strconv.Quote(f.Value.String())))
			}
		}
	}

	if *help {
		usage()
		os.Exit(0)
	}
	if *printVersion {
		fmt.Fprintf(os.Stderr, "%s %s\n", os.Args[0], version)
		os.Exit(0)
	}

	if *healthcheck {
		if err := checkHealth(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	// Do extra validation on arguments and figure out what user asked us to do.
	if *connectTimeout < 0 {
		fail(nil, "The -connect-timeout argument must not be negative.")
	}
	if *keepaliveTime < 0 {
		fail(nil, "The -keepalive-time argument must not be negative.")
	}
	if *pollUp < 0 {
		fail(nil, "The -poll-interval-up argument must not be negative.")
	}
	if *pollDown < 0 {
		fail(nil, "The -poll-interval-down argument must not be negative.")
	}
	if *maxTime < 0 {
		fail(nil, "The -max-time argument must not be negative.")
	}
	if *maxMsgSz < 0 {
		fail(nil, "The -max-msg-sz argument must not be negative.")
	}
	if *plaintext && *insecure {
		fail(nil, "The -plaintext and -insecure arguments are mutually exclusive.")
	}
	if *plaintext && *cert != "" {
		fail(nil, "The -plaintext and -cert arguments are mutually exclusive.")
	}
	if *plaintext && *key != "" {
		fail(nil, "The -plaintext and -key arguments are mutually exclusive.")
	}
	if (*key == "") != (*cert == "") {
		fail(nil, "The -cert and -key arguments must be used together and both be present.")
	}
	mcpToken, problem := checkMCPFlags()
	if problem != "" {
		fail(nil, "%s", problem)
	}
	for _, h := range allowHosts {
		if err := checkAllowedHost(h); err != nil {
			fail(nil, "The -allow-host argument %q is not valid: %v.", h, err)
		}
	}
	for _, h := range uploadHosts {
		if h == noUploads && len(uploadHosts) == 1 {
			break
		}
		if err := upload.CheckHost(h); err != nil {
			fail(nil, "The -upload-host argument %q is not valid: %v.", h, err)
		}
	}
	if *publicURL != "" {
		u, err := parsePublicURL(*publicURL)
		if err != nil {
			fail(nil, "The -public-url argument is not valid: %v.", err)
		}
		*publicURL = u.String()
		allowHosts = append(allowHosts, u.Hostname())
	}

	if flags.NArg() != 1 {
		fail(nil, "This program requires exactly one arg: the host:port of gRPC server.")
	}
	target := flags.Arg(0)

	if len(protoset) > 0 && len(reflHeaders) > 0 {
		warn("The -reflect-header argument is not used when -protoset files are used.")
	}
	if len(protoset) > 0 && len(protoFiles) > 0 {
		fail(nil, "Use either -protoset files or -proto files, but not both.")
	}
	if len(importPaths) > 0 && len(protoFiles) == 0 {
		warn("The -import-path argument is not used unless -proto files are used.")
	}
	if !reflection.val && len(protoset) == 0 && len(protoFiles) == 0 {
		fail(nil, "No protoset files or proto files specified and -use-reflection set to false.")
	}
	if !strings.HasPrefix(*basePath, "/") {
		fail(nil, `The -base-path must begin with a slash ("/")`)
	}

	assetNames := map[string]string{}
	checkAssetNames(assetNames, extraJS, true)
	checkAssetNames(assetNames, extraCSS, true)
	checkAssetNames(assetNames, otherAssets, false)

	// Protoset or protofiles provided and -use-reflection unset
	if !reflection.set && (len(protoset) > 0 || len(protoFiles) > 0) {
		reflection.val = false
	}

	configs, err := computeSvcConfigs()
	if err != nil {
		fail(err, "Invalid services/methods indicated")
	}

	var verbosity int
	switch {
	case *veryVeryVerbose:
		verbosity = 3
	case *veryVerbose:
		verbosity = 2
	case *verbose:
		verbosity = 1
	}

	if verbosity == 1 {
		// verbose will let grpc package print warnings and errors
		grpclog.SetLoggerV2(grpclog.NewLoggerV2(io.Discard, os.Stdout, io.Discard))
	} else if verbosity > 1 {
		// very verbose will let grpc package log info
		// and very very verbose turns up the verbosity
		grpcVerbosity := 0
		if verbosity > 2 {
			grpcVerbosity = 5
		}
		grpclog.SetLoggerV2(grpclog.NewLoggerV2WithVerbosity(os.Stdout, io.Discard, io.Discard, grpcVerbosity))
	}

	var examplesOpt standalone.HandlerOption
	if *examplesFile != "" {
		func() {
			f, err := os.Open(*examplesFile)
			if err != nil {
				if os.IsNotExist(err) {
					fail(nil, "File %q does not exist", *examplesFile)
				} else {
					fail(err, "Failed to open %q", *examplesFile)
				}
			}
			defer func() {
				_ = f.Close()
			}()
			data, err := io.ReadAll(f)
			if err != nil {
				fail(err, "Failed to read contents of %q", *examplesFile)
			}
			examplesOpt, err = standalone.WithExampleData(data)
			if err != nil {
				fail(err, "Failed to process contents of %q", *examplesFile)
			}
		}()
	}

	// Until there is something to clean up, just exit when asked to stop.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	started := make(chan struct{})
	go func() {
		select {
		case <-stop:
			os.Exit(0)
		case started <- struct{}{}:
		}
	}()

	ctx := context.Background()
	dialTime := 10 * time.Second
	if *connectTimeout > 0 {
		dialTime = floatSecondsToDuration(*connectTimeout)
	}
	initialDialTime := dialTime
	if !*requireServer && *connectTimeout == 0 {
		// don't hold up the web UI for long when the server isn't up: it
		// keeps checking for the server once it has started
		initialDialTime = 3 * time.Second
	}
	dialCtx, cancel := context.WithTimeout(ctx, initialDialTime)
	defer cancel()
	var opts []grpc.DialOption
	if *keepaliveTime > 0 {
		timeout := floatSecondsToDuration(*keepaliveTime)
		opts = append(opts, grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:    timeout,
			Timeout: timeout,
		}))
	}
	if *maxMsgSz > 0 {
		opts = append(opts, grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(*maxMsgSz)))
	}
	if *pollDown > 0 {
		// While the server is down, gRPC waits longer and longer between
		// connection attempts (up to two minutes). Cap that at the polling
		// interval, so that RPCs work soon after the server comes up.
		bo := backoff.DefaultConfig
		bo.MaxDelay = max(floatSecondsToDuration(*pollDown), bo.BaseDelay)
		opts = append(opts, grpc.WithConnectParams(grpc.ConnectParams{Backoff: bo, MinConnectTimeout: dialTime}))
	}

	if *expandHeaders {
		var err error
		addlHeaders, err = grpcurl.ExpandHeaders(addlHeaders)
		if err != nil {
			fail(err, "Failed to expand additional headers")
		}
		rpcHeaders, err = grpcurl.ExpandHeaders(rpcHeaders)
		if err != nil {
			fail(err, "Failed to expand rpc headers")
		}
		reflHeaders, err = grpcurl.ExpandHeaders(reflHeaders)
		if err != nil {
			fail(err, "Failed to expand reflection headers")
		}
		defHeaders, err = grpcurl.ExpandHeaders(defHeaders)
		if err != nil {
			fail(err, "Failed to expand default headers")
		}
	}

	var creds credentials.TransportCredentials
	if !*plaintext {
		tlsConf, err := grpcurl.ClientTLSConfig(*insecure, *cacert, *cert, *key)
		if err != nil {
			fail(err, "Failed to create TLS config")
		}
		creds = credentials.NewTLS(tlsConf)

		// can use either -servername or -authority; but not both
		if *serverName != "" && *authority != "" {
			if *serverName == *authority {
				warn("Both -servername and -authority are present; prefer only -authority.")
			} else {
				fail(nil, "Cannot specify different values for -servername and -authority.")
			}
		}
		overrideName := *serverName
		if overrideName == "" {
			overrideName = *authority
		}

		if overrideName != "" {
			opts = append(opts, grpc.WithAuthority(overrideName))
		}
	} else if *authority != "" {
		opts = append(opts, grpc.WithAuthority(*authority))
	}
	network := "tcp"
	if isUnixSocket != nil && isUnixSocket() {
		network = "unix"
	}
	serverUp := true
	cc, err := dial(dialCtx, network, target, creds, *connectFailFast, opts...)
	if err != nil {
		if *requireServer {
			fail(err, "Failed to dial target host %q", target)
		}
		serverUp = false
		warn("Can't connect to %q yet (%v). Starting anyway; the schema will load once the server is up.", target, err)
		// connects in the background, and again whenever RPCs need it
		if cc, err = lazyDial(network, target, creds, opts...); err != nil {
			fail(err, "Failed to set up a connection to target host %q", target)
		}
	}

	// loadSchema finds the methods to expose and all known files. It runs at
	// start up, and again whenever the web UI asks to reload the schema (so
	// it re-reads proto and protoset files, and asks the server again).
	loadSchema := func(ctx context.Context) ([]*desc.MethodDescriptor, []*desc.FileDescriptor, error) {
		var fileSource grpcurl.DescriptorSource
		if len(protoset) > 0 {
			var err error
			fileSource, err = grpcurl.DescriptorSourceFromProtoSets(protoset...)
			if err != nil {
				return nil, nil, fmt.Errorf("failed to process proto descriptor sets: %w", err)
			}
		} else if len(protoFiles) > 0 {
			var err error
			fileSource, err = grpcurl.DescriptorSourceFromProtoFiles(importPaths, protoFiles...)
			if err != nil {
				return nil, nil, fmt.Errorf("failed to process proto source files: %w", err)
			}
		}
		descSource := fileSource
		if reflection.val {
			md := grpcurl.MetadataFromHeaders(append(addlHeaders, reflHeaders...))
			refCtx := metadata.NewOutgoingContext(ctx, md)
			refClient := grpcreflect.NewClientAuto(refCtx, cc)
			refClient.AllowMissingFileDescriptors()
			// done with the reflection stream once everything is loaded
			defer refClient.Reset()
			reflSource := grpcurl.DescriptorSourceFromServer(ctx, refClient)
			if fileSource != nil {
				descSource = compositeSource{reflSource, fileSource}
			} else {
				descSource = reflSource
			}
		}
		methods, err := getMethods(descSource, configs)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to compute set of methods to expose: %w", err)
		}
		allFiles, err := grpcurl.GetAllFiles(descSource)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to enumerate all proto files: %w", err)
		}
		return methods, allFiles, nil
	}

	// arrange for the RPCs (and the database) to be cleanly shutdown
	var store *storage.Store
	var mcpServer *mcpserver.Server
	reset := func() {
		if mcpServer != nil {
			mcpServer.Close()
			mcpServer = nil
		}
		if store != nil {
			_ = store.Close()
			store = nil
		}
		if cc != nil {
			cc.Close()
			cc = nil
		}
	}
	defer reset()
	exit = func(code int) {
		// since defers aren't run by os.Exit...
		reset()
		os.Exit(code)
	}

	var methods []*desc.MethodDescriptor
	var allFiles []*desc.FileDescriptor
	if serverUp || !reflection.val {
		// without reflection, the schema doesn't come from the server
		methods, allFiles, err = loadSchema(ctx)
		if err != nil {
			fail(err, "Failed to load the RPC schema")
		}
	}

	handlerOpts := []standalone.HandlerOption{
		standalone.WithSchemaReloader(loadSchema),
		standalone.WithServerID(serverID(target, *authority, *serverName, network == "unix")),
	}
	if *pollUp > 0 || *pollDown > 0 {
		handlerOpts = append(handlerOpts, standalone.WithServerPolling(ctx, standalone.ProbeConn(cc),
			floatSecondsToDuration(*pollUp), floatSecondsToDuration(*pollDown)))
	}
	if len(defHeaders) > 0 {
		handlerOpts = append(handlerOpts, standalone.WithDefaultMetadata(defHeaders))
	}
	if len(addlHeaders) > 0 || len(rpcHeaders) > 0 {
		handlerOpts = append(handlerOpts, standalone.WithMetadata(append(addlHeaders, rpcHeaders...)))
	}
	if len(prsvHeaders) > 0 {
		handlerOpts = append(handlerOpts, standalone.PreserveHeaders(prsvHeaders))
	}
	if verbosity > 0 {
		handlerOpts = append(handlerOpts, standalone.WithInvokeVerbosity(verbosity))
	}
	if debug.set {
		handlerOpts = append(handlerOpts, standalone.WithClientDebug(debug.val))
	}
	if examplesOpt != nil {
		handlerOpts = append(handlerOpts, examplesOpt)
	}
	if hosts := chooseUploadHosts(append([]string{*bind}, allowHosts...), uploadHosts); len(hosts) > 0 {
		handlerOpts = append(handlerOpts, standalone.WithUploads(hosts...))
	}
	handlerOpts = append(handlerOpts, standalone.EmitDefaults(*emitDefaults))
	handlerOpts = append(handlerOpts, configureJSandCSS(extraJS, standalone.AddJSFile)...)
	handlerOpts = append(handlerOpts, configureJSandCSS(extraCSS, standalone.AddCSSFile)...)
	handlerOpts = append(handlerOpts, configureAssets(otherAssets)...)
	handlerOpts = append(handlerOpts, standalone.WithGRPCOptions(gRPCOptions))
	dbExplicit := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "db" {
			dbExplicit = true
		}
	})
	<-started // from here on, serve handles stop
	dbFile, dbNotice := chooseDatabase(*bind, *dbPath, dbExplicit)
	if dbNotice != "" {
		fmt.Fprintln(os.Stderr, dbNotice)
	}
	if dbFile != "" {
		if store, err = storage.Open(dbFile); err != nil {
			if *mcpEnabled {
				fail(err, "Failed to open the database, which -mcp needs")
			}
			warn("Failed to open database, so the web UI will keep history and saved requests in the browser: %v", err)
			store = nil
		} else {
			handlerOpts = append(handlerOpts, standalone.WithStorage(store.Handler()))
		}
	}

	// the address of the web UI, if known; set before it serves requests
	var pageURL string
	if *mcpEnabled {
		if store == nil {
			fail(nil, "The -mcp argument needs a database to keep permissions in. Use -db=path.")
		}
		mcpServer, err = mcpserver.New(store, mcpserver.Options{
			BearerToken:     mcpToken,
			AllowAll:        *mcpAllowAll,
			ApprovalTimeout: floatSecondsToDuration(*mcpApprovalTimeout),
			MaxCallTime:     floatSecondsToDuration(*maxTime),
			SecretHeaders:   reflHeaders,
			FilesDir:        homePath(*mcpFiles),
			PageURL:         func() string { return pageURL },
			Version:         version,
		})
		if err != nil {
			fail(err, "Failed to set up the MCP server")
		}
		handlerOpts = append(handlerOpts, standalone.WithMCP(mcpServer))
	}

	handler := standalone.Handler(cc, target, methods, allFiles, handlerOpts...)
	if *maxTime > 0 {
		timeout := floatSecondsToDuration(*maxTime)
		// enforce the timeout by wrapping the handler and inserting a
		// context timeout for invocation calls
		orig := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/invoke/") {
				ctx, cancel := context.WithTimeout(r.Context(), timeout)
				defer cancel()
				r = r.WithContext(ctx)
			}
			orig.ServeHTTP(w, r)
		})
	}

	if verbosity > 0 {
		// wrap the handler with one that performs more logging of what's going on
		orig := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// these hold the MCP token and what the assistant isn't shown, and
			// some of them never end
			private := *mcpEnabled && (r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/assistant/"))
			// addresses that files are uploaded to are credentials, and files are large
			private = private || r.URL.Path == "/upload" || strings.HasPrefix(r.URL.Path, "/upload/")
			if verbosity > 1 && !private {
				// TODO: the web form never sends binary request body; but maybe a custom
				//  JS addition could, so maybe this should be a custom printer of the request
				//  like we have for the response below?
				if req, err := httputil.DumpRequest(r, verbosity > 2); err != nil {
					internal.LogErrorf("could not dump request: %v", err)
				} else {
					internal.LogInfof("received request:\n%s", string(req))
				}
				var recorder httptest.ResponseRecorder
				if verbosity > 2 {
					recorder.Body = &bytes.Buffer{}
				}
				tee := teeWriter{w: []http.ResponseWriter{w, &recorder}}
				w = &tee
				defer func() {
					// in case handler never called Write or WriteHeader:
					tee.mirrorHeaders()

					if resp, err := dumpResponse(recorder.Result(), verbosity > 2); err != nil {
						internal.LogErrorf("could not dump response: %v", err)
					} else {
						internal.LogInfof("sent response:\n%s", resp)
					}
				}()
			}

			cs := codeSniffer{w: w}
			orig.ServeHTTP(&cs, r)

			millis := time.Since(start).Nanoseconds() / (1000 * 1000)
			internal.LogInfof("%s %s %s %d %dms %dbytes", r.RemoteAddr, r.Method, r.RequestURI, cs.code, millis, cs.size)
		})
	}
	if *basePath != "/" {
		withoutSlash := strings.TrimSuffix(*basePath, "/")
		mux := http.NewServeMux()
		// the mux will correctly redirect the bare path (without trailing slash)
		mux.Handle(withoutSlash+"/", http.StripPrefix(withoutSlash, handler))
		handler = mux
	}

	// This stops other websites from reaching the UI through DNS rebinding (a
	// hostile domain that resolves to this machine), which could otherwise read
	// stored history and saved requests, invoke RPCs, or allow calls.
	handler = requireKnownHost(handler, *bind, allowHosts)

	listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", *bind, *port))
	if err != nil {
		fail(err, "Failed to listen on port %d", *port)
	}

	path := *basePath
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}
	uiURL := fmt.Sprintf("http://%s:%d%s", *bind, listener.Addr().(*net.TCPAddr).Port, path)
	switch {
	case *publicURL != "":
		fmt.Printf("Listening on %s\n", uiURL)
		uiURL = *publicURL
		pageURL = uiURL
	case isLoopback(*bind):
		pageURL = uiURL
	}
	fmt.Printf("gRPC Web UI available at %s\n", uiURL)
	if *mcpEnabled {
		fmt.Printf("MCP server available at %smcp\n", uiURL)
		if *port == 0 {
			fmt.Println("Use -port to keep this address the same between runs.")
		}
	}

	if *openBrowser {
		go func() {
			if err := browser.OpenURL(uiURL); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to open browser: %v\n", err)
			}
		}()
	}
	var closeCalls func()
	if mcpServer != nil {
		closeCalls = mcpServer.Close
	}
	if err := serve(listener, handler, stop, closeCalls, stopGrace); err != nil {
		fail(err, "Failed to serve web UI")
	}
	exit(0)
}

// stopGrace is how long requests get to finish, and then again to notice that
// they were cancelled. Docker kills a container after 10 seconds.
const stopGrace = 2 * time.Second

// serve serves requests until a signal arrives on stop. It then ends the
// assistant's calls with closeCalls (if not nil), and waits for requests to
// finish, cancelling those that take longer than grace.
func serve(l net.Listener, h http.Handler, stop chan os.Signal, closeCalls func(), grace time.Duration) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := &http.Server{Handler: h, BaseContext: func(net.Listener) context.Context { return ctx }}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(l) }()
	select {
	case err := <-failed:
		return err
	case <-stop:
	}
	signal.Stop(stop) // a second one ends it at once
	fmt.Println("Stopping.")

	if closeCalls != nil {
		closeCalls()
	}
	late := time.AfterFunc(grace, cancel)
	defer late.Stop()
	limit, done := context.WithTimeout(context.Background(), 2*grace)
	defer done()
	if srv.Shutdown(limit) != nil {
		_ = srv.Close()
	}
	return nil
}

// parsePublicURL checks a -public-url value and adds a slash at its end.
func parsePublicURL(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	switch {
	case err != nil:
		return nil, err
	case u.Scheme != "http" && u.Scheme != "https":
		return nil, fmt.Errorf(`it must start with "http://" or "https://"`)
	case u.Hostname() == "":
		return nil, fmt.Errorf("it has no host name")
	case u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return nil, fmt.Errorf("it must only have a host, a port and a path")
	}
	if !strings.HasSuffix(u.Path, "/") {
		u = u.JoinPath("/")
	}
	return u, nil
}

// checkHealth returns an error unless the web UI answers.
func checkHealth() error {
	if *port == 0 {
		args, err := runningArgs("/proc", os.Getpid())
		if err != nil {
			return err
		}
		// they were valid when that process parsed them
		_ = flags.Parse(args)
		if *port == 0 {
			return fmt.Errorf("the running grpcui has no fixed -port, so its address isn't known")
		}
	}
	client := http.Client{
		Timeout:       3 * time.Second,
		Transport:     &http.Transport{}, // no proxy
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Get(healthURL(*bind, *port, *basePath))
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the web UI answered %s", resp.Status)
	}
	return nil
}

// healthURL returns the address of the web UI on this machine.
func healthURL(bindAddr string, port int, basePath string) string {
	host := strings.Trim(bindAddr, "[]")
	if host == "" {
		host = "127.0.0.1"
	} else if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		if host = "127.0.0.1"; ip.To4() == nil {
			host = "::1"
		}
	}
	u := url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(port)), Path: strings.TrimSuffix(basePath, "/") + "/"}
	return u.String()
}

// runningArgs returns the arguments of the grpcui process with the lowest ID
// other than self, from a Linux proc file system.
func runningArgs(proc string, self int) ([]string, error) {
	entries, _ := os.ReadDir(proc)
	lowest := 0
	var found []string
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self || lowest != 0 && pid > lowest {
			continue
		}
		b, err := os.ReadFile(filepath.Join(proc, e.Name(), "cmdline"))
		if err != nil {
			continue
		}
		args := strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
		if filepath.Base(args[0]) == "grpcui" {
			lowest, found = pid, args[1:]
		}
	}
	if lowest == 0 {
		return nil, fmt.Errorf("found no running grpcui; give its -port")
	}
	return found, nil
}

// noUploads is the -upload-host argument that turns uploads off.
const noUploads = "none"

// chooseUploadHosts returns the hosts that flows may upload files to. Who can
// open the web UI over the network, also through a reverse proxy, must not reach
// hosts through it that the user didn't name. names are the -bind address and
// the other names that the web UI answers to.
func chooseUploadHosts(names, given []string) []string {
	switch {
	case len(given) == 1 && given[0] == noUploads:
		return nil
	case len(given) > 0:
		return given
	case !slices.ContainsFunc(names, func(n string) bool { return !isLoopback(n) }):
		return []string{upload.AnyHost}
	}
	return nil
}

// homePath replaces a "~" at the start of a path, which shells leave there in
// arguments such as -mcp-files=~/x.
func homePath(path string) string {
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return path
}

// checkMCPFlags checks the flags for the MCP server and returns the token, or
// what is wrong.
func checkMCPFlags() (token, problem string) {
	if !*mcpEnabled {
		flags.Visit(func(f *flag.Flag) {
			if strings.HasPrefix(f.Name, "mcp-") {
				warn("The -%s argument is not used without -mcp.", f.Name)
			}
		})
		return "", ""
	}
	if t := *mcpApprovalTimeout; !(t >= 5 && t <= 3600) {
		return "", "The -mcp-approval-timeout argument must be from 5 to 3600."
	}
	if *mcpTokenFile != "" {
		b, err := os.ReadFile(*mcpTokenFile)
		if err != nil {
			return "", fmt.Sprintf("Failed to read the -mcp-token-file: %v", err)
		}
		token = strings.TrimSpace(string(b))
		if len(token) < 32 {
			return "", "The token in the -mcp-token-file must have at least 32 characters."
		}
		for _, c := range []byte(token) {
			if c <= ' ' || c > '~' {
				return "", "The token in the -mcp-token-file must not have spaces or special characters."
			}
		}
	}
	if !isLoopback(*bind) {
		if token == "" {
			return "", fmt.Sprintf("With -bind=%s, -mcp needs -mcp-token-file, so that others on the network can't call methods through it.", *bind)
		}
		warn("Anyone who can open the web UI can allow the assistant's calls. The MCP token only protects /mcp.")
	}
	if *mcpAllowAll {
		warn("The assistant can call every method in the web UI without asking you, also those that change or delete data (-mcp-allow-all).")
	}
	if *mcpFiles != "" {
		if info, err := os.Stat(homePath(*mcpFiles)); err != nil || !info.IsDir() {
			return "", fmt.Sprintf("The -mcp-files argument %q is not a folder.", *mcpFiles)
		}
	}
	if len(prsvHeaders) > 0 {
		warn("The -preserve-header argument doesn't apply to the assistant's calls.")
	}
	return token, ""
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage:
	%s [flags] [address]

Starts a web server that hosts a web UI for sending RPCs to the given address.

The address will typically be in the form "host:port" where host can be an IP
address or a hostname and port is a numeric port or service name. If an IPv6
address is given, it must be surrounded by brackets, like "[2001:db8::1]". For
Unix variants, if a -unix=true flag is present, then the address must be the
path to the domain socket.

Most flags control how the connection to the gRPC server is established. The
web server listens without TLS, on localhost by default (see -bind and -port).

Available flags:
`, os.Args[0])
	flags.PrintDefaults()
}

// defaultDBPath returns the default -db path: grpcui.db in a grpcui folder
// of the user's configuration directory, or "" if there is none.
func defaultDBPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "grpcui", "grpcui.db")
}

func prettify(docString string) string {
	parts := strings.Split(docString, "\n")

	// cull empty lines and also remove trailing and leading spaces
	// from each line in the doc string
	j := 0
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		parts[j] = part
		j++
	}

	return strings.Join(parts[:j], "\n")
}

func warn(msg string, args ...interface{}) {
	msg = fmt.Sprintf("Warning: %s\n", msg)
	fmt.Fprintf(os.Stderr, msg, args...)
}

func fail(err error, msg string, args ...interface{}) {
	if err != nil {
		msg += ": %v"
		args = append(args, err)
	}
	fmt.Fprintf(os.Stderr, msg, args...)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		exit(1)
	} else {
		// nil error means it was CLI usage issue
		fmt.Fprintf(os.Stderr, "Try '%s -help' for more details.\n", os.Args[0])
		exit(2)
	}
}

func checkAssetNames(soFar map[string]string, names []string, requireFile bool) {
	for _, n := range names {
		st, err := os.Stat(n)
		if err != nil {
			if os.IsNotExist(err) {
				fail(nil, "File %q does not exist", n)
			} else {
				fail(err, "Failed to check existence of file %q", n)
			}
		}
		if requireFile && st.IsDir() {
			fail(nil, "Path %q is a folder, not a file", n)
		}

		base := filepath.Base(n)
		if existing, ok := soFar[base]; ok {
			fail(nil, "Multiple assets with the same base name specified: %s and %s", existing, n)
		}
		soFar[base] = n
	}
}

func configureJSandCSS(names []string, fn func(string, func() (io.ReadCloser, error)) standalone.HandlerOption) []standalone.HandlerOption {
	opts := make([]standalone.HandlerOption, len(names))
	for i := range names {
		name := names[i] // no loop variable so that we don't close over loop var in lambda below
		open := func() (io.ReadCloser, error) {
			return os.Open(name)
		}
		opts[i] = fn(filepath.Base(name), open)
	}
	return opts
}

func configureAssets(names []string) []standalone.HandlerOption {
	opts := make([]standalone.HandlerOption, len(names))
	for i := range names {
		name := names[i] // no loop variable so that we don't close over loop var in lambdas below
		st, err := os.Stat(name)
		if err != nil {
			fail(err, "failed to inspect file %q", name)
		}
		if st.IsDir() {
			open := func(p string) (io.ReadCloser, error) {
				path := filepath.Join(name, p)
				st, err := os.Stat(path)
				if err == nil && st.IsDir() {
					// Strangely, os.Open does not return an error if given a directory
					// and instead returns an empty reader :(
					// So check that first and return a 404 if user indicates directory name
					return nil, os.ErrNotExist
				}
				return os.Open(path)
			}
			opts[i] = standalone.ServeAssetDirectory(filepath.Base(name), open)
		} else {
			open := func() (io.ReadCloser, error) {
				return os.Open(name)
			}
			opts[i] = standalone.ServeAssetFile(filepath.Base(name), open)
		}
	}
	return opts
}

type svcConfig struct {
	includeService bool
	includeMethods map[string]struct{}
}

func getMethods(source grpcurl.DescriptorSource, configs map[string]*svcConfig) ([]*desc.MethodDescriptor, error) {
	servicesConfigured := len(configs) > 0
	allServices, err := source.ListServices()
	if err != nil {
		return nil, err
	}

	var descs []*desc.MethodDescriptor
	for _, svc := range allServices {
		if svc == "grpc.reflection.v1alpha.ServerReflection" || svc == "grpc.reflection.v1.ServerReflection" {
			continue
		}
		d, err := source.FindSymbol(svc)
		if err != nil {
			return nil, err
		}
		sd, ok := d.(*desc.ServiceDescriptor)
		if !ok {
			return nil, fmt.Errorf("%s should be a service descriptor but instead is a %T", d.GetFullyQualifiedName(), d)
		}
		cfg := configs[svc]
		if cfg == nil && servicesConfigured {
			// not configured to expose this service
			continue
		}
		delete(configs, svc)
		for _, md := range sd.GetMethods() {
			if cfg == nil {
				descs = append(descs, md)
				continue
			}
			_, found := cfg.includeMethods[md.GetName()]
			delete(cfg.includeMethods, md.GetName())
			if found && cfg.includeService {
				warn("Service %s already configured, so -method %s is unnecessary", svc, md.GetName())
			}
			if found || cfg.includeService {
				descs = append(descs, md)
			}
		}
		if cfg != nil && len(cfg.includeMethods) > 0 {
			// configured methods not found
			methodNames := make([]string, 0, len(cfg.includeMethods))
			for m := range cfg.includeMethods {
				methodNames = append(methodNames, fmt.Sprintf("%s/%s", svc, m))
			}
			sort.Strings(methodNames)
			return nil, fmt.Errorf("configured methods not found: %s", strings.Join(methodNames, ", "))
		}
	}

	if len(configs) > 0 {
		// configured services not found
		svcNames := make([]string, 0, len(configs))
		for s := range configs {
			svcNames = append(svcNames, s)
		}
		sort.Strings(svcNames)
		return nil, fmt.Errorf("configured services not found: %s", strings.Join(svcNames, ", "))
	}

	return descs, nil
}

func computeSvcConfigs() (map[string]*svcConfig, error) {
	if len(services) == 0 && len(methods) == 0 {
		return nil, nil
	}
	configs := map[string]*svcConfig{}
	for _, svc := range services {
		configs[svc] = &svcConfig{
			includeService: true,
			includeMethods: map[string]struct{}{},
		}
	}
	for _, fqMethod := range methods {
		svc, method := splitMethodName(fqMethod)
		if svc == "" || method == "" {
			return nil, fmt.Errorf("could not parse name into service and method names: %q", fqMethod)
		}
		cfg := configs[svc]
		if cfg == nil {
			cfg = &svcConfig{includeMethods: map[string]struct{}{}}
			configs[svc] = cfg
		}
		cfg.includeMethods[method] = struct{}{}
	}
	return configs, nil
}

func splitMethodName(name string) (svc, method string) {
	dot := strings.LastIndex(name, ".")
	slash := strings.LastIndex(name, "/")
	sep := dot
	if slash > dot {
		sep = slash
	}
	if sep < 0 {
		return "", name
	}
	return name[:sep], name[sep+1:]
}

type teeWriter struct {
	w           []http.ResponseWriter
	hdrsWritten bool
}

func (t *teeWriter) Header() http.Header {
	// we let callers modify the first set of headers, and then
	// we'll mirror them out later
	return t.w[0].Header()
}

func (t *teeWriter) Write(b []byte) (int, error) {
	t.mirrorHeaders()
	// treat first writer as authoritative (regarding return value)
	n, err := t.w[0].Write(b)
	for _, w := range t.w[1:] {
		w.Write(b)
	}
	return n, err
}

func (t *teeWriter) WriteHeader(statusCode int) {
	t.mirrorHeaders()
	for _, w := range t.w {
		w.WriteHeader(statusCode)
	}
}

// Flush sends buffered data on to the client, so live calls stream events as
// they happen.
func (t *teeWriter) Flush() {
	t.mirrorHeaders()
	_ = http.NewResponseController(t.w[0]).Flush()
}

func (t *teeWriter) mirrorHeaders() {
	if t.hdrsWritten {
		return
	}
	t.hdrsWritten = true

	source := t.w[0].Header()
	// copy hdr out to all other writers
	for _, w := range t.w[1:] {
		target := w.Header()
		// remove anything in target that doesn't belong
		for k := range target {
			if _, ok := source[k]; !ok {
				delete(target, k)
			}
		}
		// then copy over all values from source
		for k, v := range source {
			target[k] = v
		}
	}
}

type codeSniffer struct {
	w       http.ResponseWriter
	code    int
	codeSet bool
	size    int
}

func (cs *codeSniffer) Header() http.Header {
	return cs.w.Header()
}

func (cs *codeSniffer) Write(b []byte) (int, error) {
	if !cs.codeSet {
		cs.code = 200
		cs.codeSet = true
	}
	cs.size += len(b)
	return cs.w.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (cs *codeSniffer) Unwrap() http.ResponseWriter {
	return cs.w
}

func (cs *codeSniffer) WriteHeader(statusCode int) {
	if !cs.codeSet {
		cs.code = statusCode
		cs.codeSet = true
	}
	cs.w.WriteHeader(statusCode)
}

func dial(ctx context.Context, network, addr string, creds credentials.TransportCredentials, failFast bool, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
	if failFast {
		return grpcurl.BlockingDial(ctx, network, addr, creds, opts...)
	}
	// BlockingDial will return the first error returned. It is meant for interactive use.
	// If we don't want to fail fast, then we need to do a more customized dial.

	// TODO: perhaps this logic should be added to the grpcurl package, like in a new
	// BlockingDialNoFailFast function?

	dialer := &errTrackingDialer{
		dialer:  &net.Dialer{},
		network: network,
	}
	var errCreds errTrackingCreds
	if creds == nil {
		opts = append(opts, grpc.WithTransportCredentials(insecurecreds.NewCredentials()))
	} else {
		errCreds = errTrackingCreds{
			TransportCredentials: creds,
		}
		opts = append(opts, grpc.WithTransportCredentials(&errCreds))
	}

	cc, err := grpc.DialContext(ctx, addr, append(opts, grpc.WithBlock(), grpc.WithContextDialer(dialer.dial))...)
	if err == nil {
		return cc, nil
	}

	// prefer last observed TLS handshake error if there is one
	if err := errCreds.err(); err != nil {
		return nil, err
	}
	// otherwise, use the error the dialer last observed
	if err := dialer.err(); err != nil {
		return nil, err
	}
	// if we have no better source of error message, use what grpc.DialContext returned
	return nil, err
}

// lazyDial returns a connection to addr that connects in the background,
// instead of waiting for the server like dial does.
func lazyDial(network, addr string, creds credentials.TransportCredentials, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
	if creds == nil {
		creds = insecurecreds.NewCredentials()
	}
	var dialer net.Dialer
	return grpc.Dial(addr, append(opts,
		grpc.WithTransportCredentials(creds),
		grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		}),
	)...)
}

type errTrackingCreds struct {
	credentials.TransportCredentials

	mu      sync.Mutex
	lastErr error
}

func (c *errTrackingCreds) ClientHandshake(ctx context.Context, addr string, rawConn net.Conn) (net.Conn, credentials.AuthInfo, error) {
	conn, auth, err := c.TransportCredentials.ClientHandshake(ctx, addr, rawConn)
	if err != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.lastErr = err
	}
	return conn, auth, err
}

func (c *errTrackingCreds) err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

type errTrackingDialer struct {
	dialer  *net.Dialer
	network string

	mu      sync.Mutex
	lastErr error
}

func (c *errTrackingDialer) dial(ctx context.Context, addr string) (net.Conn, error) {
	conn, err := c.dialer.DialContext(ctx, c.network, addr)
	if err != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.lastErr = err
	}
	return conn, err
}

func (c *errTrackingDialer) err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

func dumpResponse(r *http.Response, includeBody bool) (string, error) {
	// NB: not using httputil.DumpResponse because it writes binary data in the body which is
	//  not useful in the log (and can cause unexpected behavior when writing to a terminal,
	//  which may interpret some byte sequences as control codes).
	var buf bytes.Buffer
	buf.WriteString(r.Status)
	buf.WriteRune('\n')
	if err := r.Header.Write(&buf); err != nil {
		return "", err
	}
	if includeBody {
		buf.WriteRune('\n')
		ct := strings.ToLower(r.Header.Get("content-type"))
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil {
			mt = ct
		}
		isText := strings.HasPrefix(mt, "text/") ||
			mt == "application/json" ||
			mt == "application/javascript" ||
			mt == "application/x-www-form-urlencoded" ||
			mt == "multipart/form-data" ||
			mt == "application/xml"
		if isText {
			if _, err := io.Copy(&buf, r.Body); err != nil {
				return "", err
			}
		} else {
			first := true
			var block [32]byte
			for {
				n, err := r.Body.Read(block[:])
				if n > 0 {
					if first {
						buf.WriteString("(binary body; encoded in hex)\n")
						first = false
					}
					for i := 0; i < n; i += 8 {
						end := i + 8
						if end > n {
							end = n
						}
						buf.WriteString(hex.EncodeToString(block[i:end]))
						buf.WriteRune(' ')
					}
					buf.WriteRune('\n')
				}
				if err == io.EOF {
					break
				} else if err != nil {
					return "", err
				}
			}
		}
	}
	return buf.String(), nil
}

// isLoopback reports whether the bind address only accepts connections from
// this machine.
func isLoopback(bindAddr string) bool {
	if strings.EqualFold(bindAddr, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(bindAddr, "[]"))
	return ip != nil && ip.IsLoopback()
}

// serverID returns the name under which settings for a server are kept. The
// address alone may not tell servers apart: a proxy can send requests to
// different ones depending on the authority.
func serverID(target, authority, serverName string, unix bool) string {
	id := target
	if authority == "" {
		authority = serverName
	}
	if authority != "" {
		id += " (authority " + authority + ")"
	}
	if unix {
		id += " (unix)"
	}
	return id
}

// chooseDatabase returns the database file to open for the given -bind
// address and -db path ("" for none), and whether -db was given explicitly.
// It also returns a message to print, or "". The database holds request
// metadata (often credentials), so when the web UI is reachable from other
// machines it is only used if asked for.
func chooseDatabase(bindAddr, dbPath string, explicit bool) (path, notice string) {
	switch {
	case dbPath == "" || isLoopback(bindAddr):
		return dbPath, ""
	case !explicit:
		return "", fmt.Sprintf("The web UI is reachable from other machines (-bind=%s), so history and saved requests are kept in each browser; use -db=path to keep them in a shared database.", bindAddr)
	default:
		return dbPath, fmt.Sprintf("Warning: the web UI is reachable from other machines (-bind=%s), so anyone who can reach it can read the history stored in %s (including request metadata such as credentials) and its saved requests.", bindAddr, dbPath)
	}
}

// checkAllowedHost checks an -allow-host value.
func checkAllowedHost(host string) error {
	switch {
	case strings.TrimSpace(host) == "":
		return fmt.Errorf("it is empty")
	case strings.ContainsAny(host, "/ \t"):
		return fmt.Errorf("it must be a host name")
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return fmt.Errorf("it must not include a port")
	}
	return nil
}

// normalizeHost returns a host name in the form compared by
// requireKnownHost: lower case, with no brackets or trailing dot.
func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]")), ".")
}

// requireKnownHost wraps h so that it rejects requests whose Host header isn't
// localhost, the bind address, one of allowedHosts (host names without a port,
// compared without regard to case) or an IP address. If the bind address is a
// loopback one, so must the IP address be. Otherwise any will do, as only a
// name can be made to resolve to this machine by someone else.
func requireKnownHost(h http.Handler, bindAddr string, allowedHosts []string) http.Handler {
	allowed := map[string]bool{"localhost": true}
	for _, a := range append([]string{bindAddr}, allowedHosts...) {
		if a = normalizeHost(a); a != "" {
			allowed[a] = true
		}
	}
	anyIP := !isLoopback(bindAddr)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if hostOnly, _, err := net.SplitHostPort(host); err == nil {
			host = hostOnly
		}
		host = normalizeHost(host)
		ip := net.ParseIP(host)
		if allowed[host] || (ip != nil && (anyIP || ip.IsLoopback())) {
			h.ServeHTTP(w, r)
			return
		}
		http.Error(w, fmt.Sprintf("grpcui doesn't answer to the host name %q. If it is yours, start grpcui with -allow-host and this name.", host), http.StatusForbidden)
	})
}

func floatSecondsToDuration(seconds float64) time.Duration {
	durationFloat := seconds * float64(time.Second)
	if durationFloat > math.MaxInt64 {
		// Avoid overflow
		return math.MaxInt64
	}
	return time.Duration(durationFloat)
}

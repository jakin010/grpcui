package standalone

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"path"
	"time"

	"github.com/jhump/protoreflect/desc"

	"github.com/fullstorydev/grpcui/internal/upload"
)

// WebFormContainerTemplateData is the param type for templates that embed the webform HTML.
// If you use WithIndexTemplate to provide an alternate HTML template for Handler, the template
// should expect a value of this type.
type WebFormContainerTemplateData struct {
	// Target is the name of the machine we are making requests to (for display purposes).
	Target string

	// WebFormContents is the generated form HTML from your ServiceDescriptors.
	WebFormContents template.HTML

	// AddlResources are additional CSS and JS files, in the form of <link> and <script>
	// tags, that we want to append to the HEAD of the index template.
	AddlResources []template.HTML
}

// HandlerOption instances allow for configuration of the standalone Handler.
type HandlerOption interface {
	apply(opts *handlerOptions)
}

// WithIndexTemplate replace the default HTML template used in Handler with the one
// given. The template will be provided an instance of WebFormContainerTemplateData
// as the data to render.
func WithIndexTemplate(tmpl *template.Template) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.indexTmpl = tmpl
	})
}

// WithCSS entirely replaces the WebFormCSS bytes used by default in Handler.
func WithCSS(css []byte) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.css = css
		opts.cssPublic = false
	})
}

// AddJS adds a JS file to Handler, serving the supplied contents at the URI
// "/s/<filename>" with a Content-Type of "text/javascript; charset=UTF-8". It
// will also be added to the AddlResources field of the WebFormContainerTemplateData
// so that it is rendered into the HEAD of the HTML page.
//
// It is safe to pass in multiple AddJS Opts to Handler. Each will be rendered in
// the order they are passed.
func AddJS(filename string, js []byte) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.tmplResources = append(opts.tmplResources, newResource(path.Join("/s", filename), js, "text/javascript; charset=utf-8", false))
	})
}

// AddJSFile is like AddJS except that the contents are provided in the form of
// a function that is used to "open" the file to read. This means that the
// contents of the file need not be eagerly loaded into memory. Each time a
// request is received for this file, the function is called.
func AddJSFile(filename string, open func() (io.ReadCloser, error)) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.tmplResources = append(opts.tmplResources, newDeferredResource(path.Join("/s", filename), open, "text/javascript; charset=utf-8"))
	})
}

// AddCSS adds a CSS file to Handler, serving the supplied contents at the URI
// "/s/<filename>" with a Content-Type of "text/css; charset=UTF-8". It
// will also be added to the AddlResources field of the WebFormContainerTemplateData
// so that it is rendered into the HEAD of the HTML page.
//
// It is safe to pass in multiple AddCSS Opts to Handler. Each will be rendered in
// the order they are passed.
func AddCSS(filename string, css []byte) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.tmplResources = append(opts.tmplResources, newResource(path.Join("/s", filename), css, "text/css; charset=utf-8", false))
	})
}

// AddCSSFile is like AddCSS except that the contents are provided in the form
// of a function that is used to "open" the file to read. This means that the
// contents of the file need not be eagerly loaded into memory. Each time a
// request is received for this file, the function is called.
func AddCSSFile(filename string, open func() (io.ReadCloser, error)) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.tmplResources = append(opts.tmplResources, newDeferredResource(path.Join("/s", filename), open, "text/css; charset=utf-8"))
	})
}

// ServeAsset will add an additional file to Handler, serving the supplied contents
// at the URI "/s/<filename>" with a Content-Type that is computed based on the given
// filename's extension.
//
// These assets could be images or other files referenced by a custom index template.
// Unlike files added via AddJS or AddCSS, they will NOT be provided to the template
// in the AddlResources field of the WebFormContainerTemplateData.
func ServeAsset(filename string, contents []byte) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.servedOnlyResources = append(opts.servedOnlyResources, newResource(path.Join("/s", filename), contents, "", false))
	})
}

// ServeAssetFile is like ServeAsset except that the contents are provided in
// the form of a function that is used to "open" the file to read. This means
// that the contents of the file need not be eagerly loaded into memory. Each
// time a request is received for this file, the function is called.
func ServeAssetFile(filename string, open func() (io.ReadCloser, error)) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.servedOnlyResources = append(opts.servedOnlyResources, newDeferredResource(path.Join("/s", filename), open, ""))
	})
}

// ServeAssetDirectory is similar to ServeAssetFile except the give name is the
// root of a subtree, which can be used to serve a directory of assets. When a
// request is received, the remaining relative path is provided to the open
// function, to indicate which path in the subtree to open. For example, if the
// given name is "foo/bar" and a request is made for "foo/bar/baz/buzz", then
// the open function will be called with "baz/buzz" as the argument.
//
// If a given path does not exist or is a directory, not a file, the open function
// should return an error that can be classified via os.IsNotExist, so that the
// server can return a "404 Not Found" status. Any other error will result in the
// server sending a "500 Internal Server Error" status.
func ServeAssetDirectory(dirname string, open func(filename string) (io.ReadCloser, error)) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.servedOnlyResources = append(opts.servedOnlyResources, newDeferredResourceFolder(path.Join("/s", dirname), open))
	})
}

// WithExamples will add examples to the UI. This function returns an error if
// it is unable to convert the given examples to JSON, which could happen if an
// example request message is not a valid request and contains invalid data or
// types (such as a channel or function).
func WithExamples(examples ...Example) (HandlerOption, error) {
	data, err := json.Marshal(examples)
	if err != nil {
		return nil, fmt.Errorf("failed to encode examples to json: %v", err)
	}
	return optFunc(func(opts *handlerOptions) {
		opts.examples = data
	}), nil
}

// WithExampleData will add examples to the UI. The given data must be valid
// JSON that can be unmarshalled as a []Example. If not, this function will
// return an error.
func WithExampleData(data []byte) (HandlerOption, error) {
	var examples []Example
	err := json.Unmarshal(data, &examples)
	if err != nil {
		return nil, fmt.Errorf("failed to decode json to examples: %v", err)
	}
	return optFunc(func(opts *handlerOptions) {
		opts.examples = data
	}), nil
}

// WithDefaultMetadata sets the default metadata in the web form to the given
// values. Each string should be in the form "name: value".
func WithDefaultMetadata(headers []string) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.defaultMetadata = headers
	})
}

// WithMetadata adds extra request metadata that will be included when an RPC
// in invoked. Each string should be in the form "name: value". If the web
// form includes conflicting metadata, the web form input will be ignored and
// the metadata supplied to this option will be sent instead.
func WithMetadata(headers []string) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.extraMetadata = headers
	})
}

// PreserveHeaders instructs the Handler to preserve the named HTTP headers
// if they are included in the invocation request, and send them as request
// metadata when invoking the RPC. If the web form includes conflicting
// metadata, the web form input will be ignored and the matching header
// value in the HTTP request will be sent instead.
func PreserveHeaders(headerNames []string) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.preserveHeaders = headerNames
	})
}

// EmitDefaults tells gRPCurl whether or not default values should be emitted
func EmitDefaults(emit bool) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.emitDefaults = emit
	})
}

// WithInvokeVerbosity indicates the level of log output from the gRPC UI server
// handler that performs RPC invocations.
func WithInvokeVerbosity(verbosity int) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.invokeVerbosity = verbosity
	})
}

// WithDebug enables console logging in the client JS. This prints extra
// information as the UI processes user input.
//
// Deprecated: Use WithClientDebug instead.
func WithDebug(debug bool) HandlerOption {
	return WithClientDebug(debug)
}

// WithClientDebug enables console logging in the client JS. This prints extra
// information as the UI processes user input.
func WithClientDebug(debug bool) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.debug = &debug
	})
}

// WithStorage makes the web UI keep its request history, saved requests,
// drafts and variables, and enables passkeys and passkey flows, through the
// given storage API, e.g. (*storage.Store).Handler() from the
// "github.com/fullstorydev/grpcui/storage" package, instead of in the
// browser's local storage. The handler serves the API under "/api/" (with
// that prefix stripped), with the same CSRF check as RPC invocations for
// every request that is not a GET or HEAD. Closing the store, if any, is up
// to the caller.
//
// The API's GET requests have no CSRF check and return everything stored,
// including request metadata, which can hold credentials: only use this
// option when the handler is reachable by trusted users only.
func WithStorage(api http.Handler) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.storage = api
	})
}

// WithServerID sets what the handler given to WithStorage keeps request
// headers, the selected environment and the assistant's permissions under. The default is the target.
// Use this if the same target address can lead to different servers, such as
// with different authorities, so that one server isn't sent headers meant
// for another.
func WithServerID(id string) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.serverID = id
	})
}

// WithMCP lets AI assistants call methods through s, which is an MCP server
// such as the one in the "github.com/fullstorydev/grpcui/mcpserver" package.
// It is served at "/mcp". The web UI shows the calls that need the user's
// permission. It requires WithStorage; Handler panics without it.
//
// Requests to "/mcp" aren't protected by a CSRF token, since they don't come
// from the web UI. It is up to s to refuse those it shouldn't answer.
func WithMCP(s MCPServer) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.mcp = s
	})
}

// WithUploads lets flows upload files to HTTP servers, such as storage with
// presigned addresses. The handler sends them, not the browser, so whoever can
// open the web UI can reach these hosts through it. Without this option, flows
// can't upload.
//
// Each host is a "name", a "name:port", "*.example.com" for all names below
// example.com, or "*" for any host. The user is asked before a file is sent to
// a host that is only allowed by "*". Handler panics if one isn't valid.
func WithUploads(hosts ...string) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		for _, h := range hosts {
			if err := upload.CheckHost(h); err != nil {
				panic("standalone: WithUploads: " + h + ": " + err.Error())
			}
		}
		opts.uploadHosts = hosts
	})
}

func WithGRPCOptions(options []string) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.gRPCurlOptions = options
	})
}

// SchemaLoader loads the RPC schema: the methods to show in the web UI, and
// all known files (see Handler).
type SchemaLoader func(ctx context.Context) ([]*desc.MethodDescriptor, []*desc.FileDescriptor, error)

// WithSchemaReloader adds a "Reload schema" button to the web UI, which calls
// load and then shows the methods it returns, without restarting the server
// or reloading the page. Use it to pick up changes after the gRPC server is
// redeployed or proto files are edited. The handler serves it as POST
// "/reload", with the same CSRF check as RPC invocations.
func WithSchemaReloader(load SchemaLoader) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.reloadSchema = load
	})
}

// ServerProbe reports whether the gRPC server can be reached: it returns nil
// when it can, and otherwise the reason it can't. It should give up when ctx
// is done.
type ServerProbe func(ctx context.Context) error

// WithServerPolling makes the handler check, in the background, whether the
// gRPC server is up by calling probe: every whenUp while the server is up,
// and every whenDown while it is down (usually much more often, so that a
// server that starts after the web UI is noticed quickly). Each time the
// server comes up, the schema is loaded again with the loader given to
// WithSchemaReloader (which this option requires), and the web UI picks up
// the new schema and shows whether the server is up. A zero or negative interval stops polling
// once the server is in that state (so with whenUp zero, polling stops once
// the server is up). Polling also stops when ctx is done.
//
// This lets the web UI start before the gRPC server: give Handler an empty
// schema, and it fills in once the server is reachable.
func WithServerPolling(ctx context.Context, probe ServerProbe, whenUp, whenDown time.Duration) HandlerOption {
	return optFunc(func(opts *handlerOptions) {
		opts.polling = &pollingOptions{ctx: ctx, probe: probe, whenUp: whenUp, whenDown: whenDown}
	})
}

type pollingOptions struct {
	ctx              context.Context
	probe            ServerProbe
	whenUp, whenDown time.Duration
}

// optFunc implements HandlerOption
type optFunc func(opts *handlerOptions)

func (f optFunc) apply(opts *handlerOptions) {
	f(opts)
}

type handlerOptions struct {
	indexTmpl           *template.Template
	css                 []byte
	cssPublic           bool
	examples            []byte
	tmplResources       []*resource
	servedOnlyResources []*resource
	defaultMetadata     []string
	extraMetadata       []string
	preserveHeaders     []string
	emitDefaults        bool
	invokeVerbosity     int
	debug               *bool
	gRPCurlOptions      []string
	storage             http.Handler
	serverID            string
	mcp                 MCPServer
	uploadHosts         []string
	reloadSchema        SchemaLoader
	polling             *pollingOptions
}

func (opts *handlerOptions) addlServedResources() []*resource {
	return append(opts.tmplResources, opts.servedOnlyResources...)
}

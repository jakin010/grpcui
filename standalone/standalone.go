package standalone

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/dynamic/grpcdynamic"
	"google.golang.org/grpc"

	"github.com/fullstorydev/grpcui"
	"github.com/fullstorydev/grpcui/internal"
	"github.com/fullstorydev/grpcui/internal/resources/standalone"
)

const csrfCookieName = "_grpcui_csrf_token"

const csrfHeaderName = "x-grpcui-csrf-token"

// Handler returns an HTTP handler that provides a fully-functional gRPC web
// UI, including the main index (with the HTML form), all needed CSS and JS
// assets, and the handlers that provide schema metadata and perform RPC
// invocations. The HTML index, CSS, and JS files can be customized and
// augmented with opts.
//
// All RPC invocations are sent to the given channel. The given target is shown
// in the header of the web UI, to show the user where their requests are being
// sent. The given methods enumerate all supported RPC methods, and the given
// files enumerate all known protobuf (for enumerating all supported message
// types, to support the use of google.protobuf.Any messages).
//
// The returned handler expects to serve resources from "/". If it will instead
// be handling a sub-path (e.g. handling "/rpc-ui/") then use http.StripPrefix.
func Handler(ch grpcdynamic.Channel, target string, methods []*desc.MethodDescriptor, files []*desc.FileDescriptor, opts ...HandlerOption) http.Handler {
	uiOpts := &handlerOptions{
		indexTmpl:      defaultIndexTemplate,
		css:            grpcui.WebFormSampleCSS(),
		cssPublic:      true,
		gRPCurlOptions: nil,
	}
	for _, o := range opts {
		o.apply(uiOpts)
	}

	var mux http.ServeMux

	// Add embedded resources bundled in standalone package TOC
	for _, assetName := range standalone.AssetNames() {
		// the index file will be handled separately
		if assetName == standalone.IndexTemplateName {
			continue
		}
		resourcePath := "/" + assetName
		handle(&mux, newResource(resourcePath, standalone.MustAsset(assetName), "", true))
	}

	// Add resources from WebFormPackage. They must match the page's HTML, so
	// browsers revalidate them (cheap, thanks to the ETag) instead of using a
	// copy left over from an older grpcui version.
	formJS := newResource("/grpc-web-form.js", grpcui.WebFormScript(), "text/javascript; charset=UTF-8", true)
	formJS.MustRevalidate = true
	handle(&mux, formJS)
	formCSS := newResource("/grpc-web-form.css", uiOpts.css, "text/css; charset=UTF-8", uiOpts.cssPublic)
	formCSS.MustRevalidate = true
	handle(&mux, formCSS)

	// Add optional resources to mux
	for _, res := range uiOpts.addlServedResources() {
		handle(&mux, res)
	}

	// Add the index page (not bundled in standalone)
	formOpts := grpcui.WebFormOptions{
		DefaultMetadata: uiOpts.defaultMetadata,
		Debug:           uiOpts.debug,
		GRPCurlOptions:  uiOpts.gRPCurlOptions,
		ServerID:        uiOpts.serverID,
	}
	if uiOpts.storage != nil {
		formOpts.StorageURI = "api"
	}
	if uiOpts.mcp != nil {
		if uiOpts.storage == nil {
			panic("standalone: WithMCP requires WithStorage")
		}
		formOpts.AssistantURI = "assistant"
	}
	if uiOpts.reloadSchema != nil {
		formOpts.ReloadURI = "reload"
	}
	if len(uiOpts.uploadHosts) > 0 {
		formOpts.UploadURI = "upload"
	}
	polling := uiOpts.polling
	if uiOpts.reloadSchema == nil {
		// nothing to do when the server comes up without a way to reload
		polling = nil
	}
	if polling != nil {
		formOpts.StatusURI = "status"
		formOpts.SchemaURI = "schema"
	}

	// Everything that depends on the schema, swapped as a whole when the
	// schema is reloaded.
	type schemaState struct {
		version  int64
		methods  []*desc.MethodDescriptor
		index    *resource
		metadata http.Handler
	}
	newSchemaState := func(version int64, methods []*desc.MethodDescriptor, files []*desc.FileDescriptor) *schemaState {
		opts := formOpts
		opts.SchemaVersion = version
		webFormHTML := grpcui.WebFormContentsWithOptions("invoke", "metadata", target, methods, opts)
		indexContents := getIndexContents(uiOpts.indexTmpl, target, webFormHTML, uiOpts.tmplResources)
		index := newResource("/", indexContents, "text/html; charset=utf-8", false)
		index.MustRevalidate = true
		return &schemaState{
			version:  version,
			methods:  methods,
			index:    index,
			metadata: grpcui.RPCMetadataHandler(methods, files),
		}
	}
	var current atomic.Pointer[schemaState]
	current.Store(newSchemaState(1, methods, files))

	// reload loads the schema again and shows it; one at a time, so a slow
	// reload can't replace a newer one
	var reloadMu sync.Mutex
	reload := func(ctx context.Context) ([]*desc.MethodDescriptor, error) {
		reloadMu.Lock()
		defer reloadMu.Unlock()
		methods, files, err := uiOpts.reloadSchema(ctx)
		if err != nil {
			return nil, err
		}
		current.Store(newSchemaState(current.Load().version+1, methods, files))
		return methods, nil
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			current.Load().index.ServeHTTP(w, r)
		} else {
			http.NotFound(w, r)
		}
	})

	if uiOpts.reloadSchema != nil {
		mux.HandleFunc("/reload", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				w.Header().Set("Allow", http.MethodPost)
				http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
				return
			}
			if !checkCSRF(w, r) {
				return
			}
			methods, err := reload(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(grpcui.WebFormSchema(methods))
		})
	}

	var status atomic.Pointer[serverStatus]
	status.Store(&serverStatus{state: "unknown"})
	if polling != nil {
		// the initial schema needs loading when the server comes up if it
		// was loaded while the server was down (so it's likely empty)
		go pollServer(polling, len(methods) == 0, &status, func(ctx context.Context) error {
			_, err := reload(ctx)
			return err
		})

		mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
			st := status.Load()
			b, _ := json.Marshal(grpcui.WebFormStatus{
				State:         st.state,
				Error:         st.err,
				SchemaVersion: current.Load().version,
			})
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(b)
		})
		mux.HandleFunc("/schema", func(w http.ResponseWriter, r *http.Request) {
			st := current.Load()
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Schema-Version", strconv.FormatInt(st.version, 10))
			_, _ = w.Write(grpcui.WebFormSchema(st.methods))
		})
	}

	invokeOpts := grpcui.InvokeOptions{
		ExtraMetadata:   uiOpts.extraMetadata,
		PreserveHeaders: uiOpts.preserveHeaders,
		EmitDefaults:    uiOpts.emitDefaults,
		Verbosity:       uiOpts.invokeVerbosity,
	}
	currentMethods := func() []*desc.MethodDescriptor { return current.Load().methods }
	rpcInvokeHandler := http.StripPrefix("/invoke", grpcui.DynamicRPCInvokeHandler(ch, currentMethods, invokeOpts))
	mux.HandleFunc("/invoke/", func(w http.ResponseWriter, r *http.Request) {
		if !checkCSRF(w, r) {
			return
		}
		rpcInvokeHandler.ServeHTTP(w, r)
	})

	if uiOpts.storage != nil {
		storageHandler := http.StripPrefix("/api", uiOpts.storage)
		mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
			// reads need no CSRF protection; everything else changes data
			if r.Method != http.MethodGet && r.Method != http.MethodHead && !checkCSRF(w, r) {
				return
			}
			storageHandler.ServeHTTP(w, r)
		})
	}

	if len(uiOpts.uploadHosts) > 0 {
		uploads := uploadHandler(uiOpts.uploadHosts)
		serveUpload := func(w http.ResponseWriter, r *http.Request) {
			if checkCSRF(w, r) {
				uploads.ServeHTTP(w, r)
			}
		}
		mux.HandleFunc("/upload", serveUpload)
		mux.HandleFunc("/upload/", serveUpload)
	}

	var mcpHandler http.Handler
	if uiOpts.mcp != nil {
		serverID := uiOpts.serverID
		if serverID == "" {
			serverID = target
		}
		var assistantHandler http.Handler
		var reloadForMCP func(ctx context.Context) error
		if uiOpts.reloadSchema != nil {
			reloadForMCP = func(ctx context.Context) error {
				_, err := reload(ctx)
				return err
			}
		}
		mcpHandler, assistantHandler = uiOpts.mcp.Attach(MCPHost{
			Target:   target,
			ServerID: serverID,
			Channel:  ch,
			Methods:  currentMethods,
			ServerState: func() (state, err string) {
				st := status.Load()
				return st.state, st.err
			},
			Reload:          reloadForMCP,
			DefaultMetadata: uiOpts.defaultMetadata,
			InvokeOptions:   invokeOpts,
			UploadHosts:     uiOpts.uploadHosts,
		})
		assistantHandler = http.StripPrefix("/assistant", assistantHandler)
		mux.HandleFunc("/assistant/", func(w http.ResponseWriter, r *http.Request) {
			// reads too: this is where calls are allowed
			if checkCSRF(w, r) {
				assistantHandler.ServeHTTP(w, r)
			}
		})
	}

	mux.HandleFunc("/metadata", func(w http.ResponseWriter, r *http.Request) {
		current.Load().metadata.ServeHTTP(w, r)
	})

	mux.HandleFunc("/examples", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Content-Type", "application/json")
		w.WriteHeader(200)
		if len(uiOpts.examples) > 0 {
			w.Write(uiOpts.examples)
		} else {
			w.Write([]byte("[]"))
		}
	})

	// make sure we always have a csrf token cookie
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mcpHandler != nil {
			// other pages must not show this one in a frame, to trick the
			// user into allowing a call
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
			if r.URL.Path == "/mcp" {
				mcpHandler.ServeHTTP(w, r) // needs no cookie
				return
			}
		}
		if _, err := r.Cookie(csrfCookieName); err != nil {
			tokenBytes := make([]byte, 32)
			if _, err := rand.Read(tokenBytes); err != nil {
				http.Error(w, "failed to create CSRF token", http.StatusInternalServerError)
				return
			}
			c := &http.Cookie{
				Name:  csrfCookieName,
				Value: base64.RawURLEncoding.EncodeToString(tokenBytes),
			}
			http.SetCookie(w, c)
		}

		mux.ServeHTTP(w, r)
	})
}

// probeTimeout is how long a check of the server may take: less than the
// time to the next check while it is down, but at least a second.
func probeTimeout(opts *pollingOptions) time.Duration {
	t := opts.whenDown
	if t <= 0 || opts.whenUp > 0 && opts.whenUp < t {
		t = opts.whenUp
	}
	return max(t, time.Second)
}

type serverStatus struct {
	state string // "unknown", "up" or "down"
	err   string
}

// pollServer checks whether the server is up until opts.ctx is done, and
// calls reload when the server comes up (and, if needsReload, the first time
// it is found up). It records what it finds in status.
func pollServer(opts *pollingOptions, needsReload bool, status *atomic.Pointer[serverStatus], reload func(context.Context) error) {
	wasUp := false
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-opts.ctx.Done():
			return
		case <-timer.C:
		}

		// give up on the check before the next one is due, so that slow
		// checks don't pile up
		probeCtx, cancel := context.WithTimeout(opts.ctx, probeTimeout(opts))
		err := opts.probe(probeCtx)
		cancel()
		if opts.ctx.Err() != nil {
			return
		}
		up := err == nil
		if up {
			if !wasUp && status.Load().state == "down" {
				internal.LogInfof("gRPC server is up")
			}
			if needsReload || !wasUp && status.Load().state == "down" {
				if err := reload(opts.ctx); err != nil {
					internal.LogErrorf("gRPC server is up, but couldn't load its schema: %v", err)
					needsReload = true
				} else {
					needsReload = false
				}
			}
			status.Store(&serverStatus{state: "up"})
		} else {
			if wasUp || status.Load().state == "unknown" {
				internal.LogInfof("gRPC server is down: %v", err)
			}
			status.Store(&serverStatus{state: "down", err: err.Error()})
		}
		wasUp = up

		next := opts.whenDown
		if up && !needsReload {
			next = opts.whenUp
		}
		if next <= 0 {
			return
		}
		timer.Reset(next)
	}
}

// checkCSRF verifies that the request's CSRF header matches its CSRF cookie.
// If not, it writes an error and returns false.
func checkCSRF(w http.ResponseWriter, r *http.Request) bool {
	c, _ := r.Cookie(csrfCookieName)
	h := r.Header.Get(csrfHeaderName)
	if c == nil || c.Value == "" || c.Value != h {
		http.Error(w, "incorrect CSRF token", http.StatusUnauthorized)
		return false
	}
	return true
}

var defaultIndexTemplate = template.Must(template.New("index.html").Parse(string(standalone.IndexTemplate())))

func getIndexContents(tmpl *template.Template, target string, webFormHTML []byte, addlResources []*resource) []byte {
	addlHTML := make([]template.HTML, 0, len(addlResources))
	for _, res := range addlResources {
		tag := res.AsHTMLTag()
		if tag != "" {
			addlHTML = append(addlHTML, template.HTML(tag))
		}
	}
	data := WebFormContainerTemplateData{
		Target:          target,
		WebFormContents: template.HTML(webFormHTML),
		AddlResources:   addlHTML,
	}

	var indexBuf bytes.Buffer
	if err := tmpl.Execute(&indexBuf, data); err != nil {
		panic(err)
	}
	return indexBuf.Bytes()
}

type resource struct {
	Path           string
	Len            int
	Open           func(string) (io.ReadCloser, error)
	ContentType    string
	ETag           string
	Public         bool
	MustRevalidate bool
}

func newResource(uriPath string, data []byte, contentType string, public bool) *resource {
	if contentType == "" {
		contentType = mime.TypeByExtension(path.Ext(uriPath))
	}
	return &resource{
		Path: uriPath,
		Open: func(_ string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(data)), nil
		},
		Len:         len(data),
		ContentType: contentType,
		ETag:        computeETag(data),
		Public:      public,
	}
}

func newDeferredResource(uriPath string, open func() (io.ReadCloser, error), contentType string) *resource {
	if contentType == "" {
		contentType = mime.TypeByExtension(path.Ext(uriPath))
	}
	return &resource{
		Path: uriPath,
		Open: func(_ string) (io.ReadCloser, error) {
			return open()
		},
		ContentType: contentType,
	}
}

func newDeferredResourceFolder(uriPath string, open func(string) (io.ReadCloser, error)) *resource {
	return &resource{
		Path: uriPath + "/",
		Open: func(filename string) (io.ReadCloser, error) {
			return open(filename)
		},
	}
}

func handle(mux *http.ServeMux, res *resource) {
	mux.Handle(res.Path, res)
	if withoutSlash := strings.TrimSuffix(res.Path, "/"); withoutSlash != res.Path {
		// if res.Path is a folder, return a 404 if the base directory is
		// requested (default behavior is a redirect to URI with trailing slash)
		mux.Handle(withoutSlash, http.NotFoundHandler())
	}
}

func (res *resource) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, err := filepath.Rel(res.Path, r.URL.Path)
	var reader io.ReadCloser
	if err == nil {
		reader, err = res.Open(name)
	}
	if err != nil {
		if os.IsNotExist(err) {
			http.NotFound(w, r)
		} else {
			http.Error(w, fmt.Sprintf("failed to open file %q: %v", r.URL.Path, err), http.StatusInternalServerError)
		}
		return
	}
	defer func() {
		_ = reader.Close()
	}()

	etag := r.Header.Get("If-None-Match")
	if etag != "" && etag == res.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	ct := res.ContentType
	if ct == "" {
		ct = mime.TypeByExtension(path.Ext(r.URL.Path))
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	var cacheSuffix string
	if res.MustRevalidate {
		cacheSuffix = "must-revalidate"
	} else {
		cacheSuffix = "max-age=3600"
	}
	if res.Public {
		w.Header().Set("Cache-Control", "public, "+cacheSuffix)
	} else {
		w.Header().Set("Cache-Control", "private, "+cacheSuffix)
	}
	if res.ETag != "" {
		w.Header().Set("ETag", res.ETag)
	}
	if res.Len > 0 {
		w.Header().Set("Content-Length", strconv.Itoa(res.Len))
	}
	_, _ = io.Copy(w, reader)
}

// AsHTMLTag returns an HTML string corresponding to a tag that would load this resource (by inspecting ContentType).
// Only supports "text/javascript" and "text/css" for ContentType.
// Returns empty string if we do not support the ContentType.
func (res *resource) AsHTMLTag() string {
	if strings.HasPrefix(res.ContentType, "text/javascript") {
		return fmt.Sprintf("<script src=\"%s\"></script>", strings.TrimLeft(res.Path, "/"))
	} else if strings.HasPrefix(res.ContentType, "text/css") {
		return fmt.Sprintf("<link rel=\"stylesheet\" href=\"%s\">", strings.TrimLeft(res.Path, "/"))
	}

	// Fallthrough as a no-op
	return ""
}

func computeETag(contents []byte) string {
	hasher := sha256.New()
	hasher.Write(contents)
	return base64.RawURLEncoding.EncodeToString(hasher.Sum(nil))
}

// HandlerViaReflection tries to query the provided connection for all services
// and methods supported by the server, and constructs a handler to serve the UI.
//
// The handler has the same properties as the one returned by Handler.
func HandlerViaReflection(ctx context.Context, cc grpc.ClientConnInterface, target string, opts ...HandlerOption) (http.Handler, error) {
	m, err := grpcui.AllMethodsViaReflection(ctx, cc)
	if err != nil {
		return nil, err
	}

	f, err := grpcui.AllFilesViaReflection(ctx, cc)
	if err != nil {
		return nil, err
	}

	// reload the same way (an option given by the caller takes precedence)
	reload := WithSchemaReloader(func(ctx context.Context) ([]*desc.MethodDescriptor, []*desc.FileDescriptor, error) {
		m, err := grpcui.AllMethodsViaReflection(ctx, cc)
		if err != nil {
			return nil, nil, err
		}
		f, err := grpcui.AllFilesViaReflection(ctx, cc)
		if err != nil {
			return nil, nil, err
		}
		return m, f, nil
	})
	opts = append([]HandlerOption{reload}, opts...)
	return Handler(cc, target, m, f, opts...), nil
}

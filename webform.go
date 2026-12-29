package grpcui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"sort"
	"strings"

	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/desc/builder"
	"github.com/jhump/protoreflect/desc/protoprint"

	"github.com/fullstorydev/grpcui/internal/reqvars"
	"github.com/fullstorydev/grpcui/internal/resources/webform"
)

var (
	webFormTemplate = template.Must(template.New("grpc web form").Parse(string(webform.Template())))

	protoPrinter = protoprint.Printer{
		Compact: true,
		Indent:  "   ",
	}
)

// WebFormContents returns an HTML form that can be embedded into a web UI to
// provide an interactive form for issuing RPCs.
//
// For a fully self-contained handler that provides both an HTML UI and the
// needed server handlers, see grpcui.UIHandler instead.
//
// The given invokeURI and metadataURI indicate the URI paths where server
// handlers are registered for invoking RPCs and querying RPC metadata,
// respectively. Handlers for these endpoints are provided via the
// RPCInvokeHandler and RPCMetadataHandler functions:
//
//	// This example uses "/rpcs" as the base URI.
//	pageHandler := func(w http.ResponseWriter, r *http.Request) {
//	  webForm := grpcui.WebFormContents("/rpcs/invoke/", "/rpcs/metadata", descs)
//	  webFormJs := grpcui.WebFormScript()
//	  generateHTMLPage(w, r, webForm, webFormJs)
//	}
//
//	// Make sure the RPC handlers are registered at the same URI paths
//	// that were used in the call to WebFormContents:
//	rpcInvokeHandler := http.StripPrefix("/rpcs/invoke", grpcui.RPCInvokeHandler(conn, descs))
//	mux.Handle("/rpcs/invoke/", rpcInvokeHandler)
//	mux.Handle("/rpcs/metadata", grpcui.RPCMetadataHandler(descs))
//	mux.HandleFunc("/rpcs/index.html", pageHandler)
//
// The given descs is a slice of methods which are exposed through the web form.
// You can use AllMethodsForServices, AllMethodsForServer, and
// AllMethodsViaReflection helper functions to build this list.
//
// The returned HTML form requires that the contents of WebFormScript() have
// already been loaded as a script in the page.
func WebFormContents(invokeURI, metadataURI string, target string, descs []*desc.MethodDescriptor) []byte {
	return WebFormContentsWithOptions(invokeURI, metadataURI, target, descs, WebFormOptions{})
}

// WebFormOptions contains optional arguments when creating a gRPCui web form.
type WebFormOptions struct {
	// The set of metadata to show in the web form by default. Each value in
	// the slice should be in the form "name: value"
	DefaultMetadata []string
	// If non-nil and true, the web form JS code will log debug information
	// to the JS console. If nil, whether debug is enabled or not depends on
	// an environment variable: GRPC_WEBFORM_DEBUG (if it's not blank, then
	// debug is enabled).
	Debug *bool
	// Any options that will be rendered before grpcurl in the grpccurl/raw request box
	GRPCurlOptions []string
	// If set, the form stores history and saved requests through the storage
	// API at this URI (see the storage package); otherwise it keeps them in
	// the browser's local storage.
	StorageURI string
	// If set, the form shows a button that reloads the schema by POSTing to
	// this URI, which must respond with WebFormSchema for the new methods.
	ReloadURI string
	// If set, the form polls this URI to show whether the gRPC server is up,
	// and fetches the schema from SchemaURI when the server reports a new
	// schema version (see WebFormStatus).
	StatusURI string
	// The URI from which the form fetches the current schema (as
	// WebFormSchema) when the status at StatusURI reports a new version.
	SchemaURI string
	// The version of the schema in descs, as reported by StatusURI.
	SchemaVersion int64
	// What the storage API at StorageURI keeps request headers and the
	// selected environment under. If empty, that is the target.
	ServerID string
	// The base URI of the endpoints for what an AI assistant does (see
	// standalone.WithMCP). If empty, the form has nothing about assistants.
	AssistantURI string
	// The base URI of the endpoints that upload files for flows (see
	// standalone.WithUploads). If empty, flows can't upload.
	UploadURI string
}

// WebFormContentsWithOptions is the same as WebFormContents except that it
// accepts an additional argument, options. This can be used to toggle the JS
// code into debug logging and can also be used to define the set of metadata to
// show in the web form by default (empty if unspecified).
func WebFormContentsWithOptions(invokeURI, metadataURI string, target string, descs []*desc.MethodDescriptor, opts WebFormOptions) []byte {
	cfg := webFormConfig{
		InvokeURI:       invokeURI,
		MetadataURI:     metadataURI,
		DefaultMetadata: []webFormMetadata{},
		Debug:           os.Getenv("GRPC_WEBFORM_DEBUG") != "",
		Target:          target,
		GRPCurlOptions:  strings.Join(opts.GRPCurlOptions, " "),
		StorageURI:      opts.StorageURI,
		ServerID:        opts.ServerID,
		AssistantURI:    opts.AssistantURI,
		UploadURI:       opts.UploadURI,
		ReloadURI:       opts.ReloadURI,
		StatusURI:       opts.StatusURI,
		SchemaURI:       opts.SchemaURI,
		SchemaVersion:   opts.SchemaVersion,
	}
	if opts.Debug != nil {
		cfg.Debug = *opts.Debug
	}
	for _, md := range opts.DefaultMetadata {
		key, val := reqvars.ParseHeader(md)
		cfg.DefaultMetadata = append(cfg.DefaultMetadata, webFormMetadata{Name: key, Value: val})
	}

	cfg.webFormSchema = newWebFormSchema(descs)

	// render the template; html/template encodes Config as JSON in the script
	params := struct {
		Target string
		Config webFormConfig
	}{
		Target: target,
		Config: cfg,
	}
	var formBuf bytes.Buffer
	if err := webFormTemplate.Execute(&formBuf, params); err != nil {
		panic(err)
	}
	return formBuf.Bytes()
}

// WebFormSchema returns, as JSON, the part of the web form's configuration
// that describes the given methods: their services, names, and definitions.
// A handler for WebFormOptions.ReloadURI responds with it, so the form can
// show the reloaded schema without reloading the page.
func WebFormSchema(descs []*desc.MethodDescriptor) []byte {
	b, err := json.Marshal(newWebFormSchema(descs))
	if err != nil {
		panic(err)
	}
	return b
}

func newWebFormSchema(descs []*desc.MethodDescriptor) webFormSchema {
	cfg := webFormSchema{
		Services: []string{},
		Methods:  map[string][]webFormMethod{},
		SvcDescs: map[string]string{},
		MtdDescs: map[string]string{},
	}

	// build list of distinct service and method names and sort them
	uniqueServices := map[string]*desc.ServiceDescriptor{}
	for _, md := range descs {
		sd := md.GetService()
		svcName := sd.GetFullyQualifiedName()
		uniqueServices[svcName] = sd
		cfg.Methods[svcName] = append(cfg.Methods[svcName], webFormMethod{
			Name:         md.GetName(),
			ClientStream: md.IsClientStreaming(),
			ServerStream: md.IsServerStreaming(),
		})

		desc, err := protoPrinter.PrintProtoToString(md)
		if err != nil {
			// generate simple description with no comments or options
			var reqStr, respStr string
			if md.IsClientStreaming() {
				reqStr = "stream "
			}
			if md.IsServerStreaming() {
				respStr = "stream "
			}
			desc = fmt.Sprintf("rpc %s (%s%s) returns (%s%s);", md.GetName(), reqStr, md.GetInputType().GetFullyQualifiedName(), respStr, md.GetOutputType().GetFullyQualifiedName())
		} else {
			desc = strings.TrimSuffix(desc, "\n")
		}
		cfg.MtdDescs[md.GetFullyQualifiedName()] = desc
	}
	for svcName, sd := range uniqueServices {
		cfg.Services = append(cfg.Services, svcName)
		// for the service description, omit the methods (we just want the
		//  service's comments and options)
		sb, err := builder.FromService(sd)
		var desc string
		if err == nil {
			for _, md := range sd.GetMethods() {
				sb.RemoveMethod(md.GetName())
			}
			if s, e := sb.Build(); e == nil {
				desc, err = protoPrinter.PrintProtoToString(s)
			}
		}
		if err != nil {
			desc = fmt.Sprintf("service %s {", sd.GetName())
		} else {
			// strip last line, trailing close brace
			tr := "\n}"
			if strings.HasSuffix(desc, "\n") {
				tr += "\n"
			}
			desc = strings.TrimSuffix(desc, tr)
		}
		cfg.SvcDescs[sd.GetFullyQualifiedName()] = desc
	}
	sort.Strings(cfg.Services)
	for _, methods := range cfg.Methods {
		sort.Slice(methods, func(i, j int) bool { return methods[i].Name < methods[j].Name })
	}
	return cfg
}

// WebFormStatus is what a handler for WebFormOptions.StatusURI responds with,
// as JSON.
type WebFormStatus struct {
	// "up" or "down" once the server has been checked, else "unknown".
	State string `json:"state"`
	// Why the server is down, if it is.
	Error string `json:"error,omitempty"`
	// Changes whenever the schema changes; the form then fetches it again
	// from WebFormOptions.SchemaURI.
	SchemaVersion int64 `json:"schemaVersion"`
}

// webFormConfig is passed to the web form's initGRPCForm function as JSON.
type webFormConfig struct {
	webFormSchema
	InvokeURI       string            `json:"invokeURI"`
	MetadataURI     string            `json:"metadataURI"`
	ReloadURI       string            `json:"reloadURI,omitempty"`
	StatusURI       string            `json:"statusURI,omitempty"`
	SchemaURI       string            `json:"schemaURI,omitempty"`
	SchemaVersion   int64             `json:"schemaVersion"`
	DefaultMetadata []webFormMetadata `json:"defaultMetadata"`
	Debug           bool              `json:"debug"`
	Target          string            `json:"target"`
	GRPCurlOptions  string            `json:"grpcurlOptions"`
	StorageURI      string            `json:"storageURI"`
	ServerID        string            `json:"serverID,omitempty"`
	AssistantURI    string            `json:"assistantURI,omitempty"`
	UploadURI       string            `json:"uploadURI,omitempty"`
}

// webFormSchema describes the methods the web form offers.
type webFormSchema struct {
	Services []string                   `json:"services"`
	Methods  map[string][]webFormMethod `json:"methods"`
	SvcDescs map[string]string          `json:"svcDescs"`
	MtdDescs map[string]string          `json:"mtdDescs"`
}

type webFormMethod struct {
	Name         string `json:"name"`
	ClientStream bool   `json:"clientStream"`
	ServerStream bool   `json:"serverStream"`
}

type webFormMetadata struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// WebFormScript returns the JavaScript that powers the web form returned by
// WebFormContents.
//
// The script is plain JavaScript with no dependencies. It defines a global
// initGRPCForm function, which the HTML from WebFormContents calls.
//
// The form fills the height of the page (100vh), with a sidebar of services,
// the request and the response side by side. It is meant to be the main
// content of the page.
//
// Note that the script, by default, does not handle CSRF protection. To add
// that, the enclosing page can define a hook that returns extra headers for
// every request the form makes, before the script runs:
//
//	window.grpcui = {
//	  requestHeaders: function(req) { return {"x-csrf-token": token}; }
//	};
//
// The hook gets an object with the request's url and method. To then check
// the token on the server-side, you will need to create a wrapper handler
// that first verifies the CSRF token header before delegating to a
// RPCInvokeHandler.
func WebFormScript() []byte {
	return webform.Script()
}

// WebFormSampleCSS returns a CSS stylesheet for styling the HTML web form
// returned by WebFormContents. It is possible for uses of the web form to
// supply their own stylesheet, but this makes it simple to use default
// styling.
func WebFormSampleCSS() []byte {
	return webform.SampleCSS()
}

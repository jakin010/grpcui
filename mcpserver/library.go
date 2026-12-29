package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fullstorydev/grpcui"
	"github.com/fullstorydev/grpcui/internal/flows"
	"github.com/fullstorydev/grpcui/internal/reqvars"
	"github.com/fullstorydev/grpcui/storage"
)

// maxImport is how many flows can be imported at once: as many as a user can
// be expected to look at.
const maxImport = 50

func (t *tools) registerLibraryTools(s *mcp.Server) {
	yes, no := true, false
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	changes := &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}
	addTool(t, s, &mcp.Tool{
		Name: "import_flows",
		Description: "Save flows in grpcui, in the format of its export files. The user may have to allow it first. " +
			"If one flow is invalid, nothing is imported. export_flows shows the format.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &no},
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["data"],"properties":{
			"data":{"type":"object","description":"{\"grpcui\":1,\"passkeyFlows\":[{\"name\",\"kind\",\"flow\"}],\"rpcFlows\":[{\"name\",\"flow\":{\"generate\":[],\"steps\":[]}}]}. Steps name their passkey flow in passkeyFlow."},
			"replace":{"type":"boolean","description":"Replace a flow that has the same name. Otherwise the new one gets a name like \"Name (2)\"."},
			"check_only":{"type":"boolean","description":"Only say what would happen."}}}`),
	}, t.importFlows)
	addTool(t, s, &mcp.Tool{
		Name:        "export_flows",
		Description: "Get saved flows as JSON, in the format that import_flows takes. The passkey flows they run are included.",
		Annotations: readOnly,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{
			"flows":{"type":"array","items":{"type":"string"},"description":"Only the flows with these names."}}}`),
	}, t.exportFlows)
	addTool(t, s, &mcp.Tool{
		Name:        "list_saved",
		Description: "List the requests the user has saved, to use with invoke_method.",
		Annotations: readOnly,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{
			"method":{"type":"string","description":"Only requests to this method, such as pkg.Service/Method."},
			"query":{"type":"string","description":"Only requests whose name or description contains this, in any case."},
			"limit":{"type":"integer","minimum":1,"maximum":100,"description":"Default 50."}}}`),
	}, t.listSaved)
	addTool(t, s, &mcp.Tool{
		Name:        "save_request",
		Description: "Save a request in grpcui for the user. They may have to allow it first. It isn't sent.",
		Annotations: changes,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["name","method"],"properties":{
			"name":{"type":"string"},
			"description":{"type":"string"},
			"method":{"type":"string","description":"Such as pkg.Service/Method."},
			"messages":{"type":"array","items":{},"description":"As in invoke_method, with variables as {{name}}."},
			"headers":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["name","value"],
				"properties":{"name":{"type":"string"},"value":{"type":"string"}}}},
			"timeout_seconds":{"type":"number","exclusiveMinimum":0}}}`),
	}, t.saveRequest)
	addTool(t, s, &mcp.Tool{
		Name:        "set_variable",
		Description: "Set a variable in an environment of your own, for run_flow and invoke_method with that environment.",
		Annotations: changes,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["environment","name","value"],"properties":{
			"environment":{"type":"string","description":"It is made if needed. You can't change the user's."},
			"name":{"type":"string"},
			"value":{"type":"string"},
			"secret":{"type":"boolean","description":"Hide the value in answers. Always so if the name suggests a credential."}}}`),
	}, t.setVariable)
	addTool(t, s, &mcp.Tool{
		Name:        "remove_variable",
		Description: "Remove a variable from an environment of your own, and the headers that flows made with it.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &no},
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["environment","name"],"properties":{
			"environment":{"type":"string"},
			"name":{"type":"string"}}}`),
	}, t.removeVariable)
	if t.host.Reload != nil {
		addTool(t, s, &mcp.Tool{
			Name:        "reload_schema",
			Description: "Load the server's methods and messages again, after it changed.",
			Annotations: changes,
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
		}, t.reloadSchema)
	}
}

// preparedImport is an import that only needs the user's permission. It can't
// be allowed for good.
type preparedImport struct {
	client string
	items  []importView
}

// importView is what the user is shown about one thing to import.
type importView struct {
	Type       string   `json:"type"` // "rpc", "passkey" or "saved"
	Name       string   `json:"name"`
	StoredName string   `json:"storedName"`
	Status     string   `json:"status"`
	Methods    []string `json:"methods"`
	Definition string   `json:"definition"`
	Before     string   `json:"before,omitempty"`
}

func (*preparedImport) covered() bool                           { return false }
func (*preparedImport) showsValues() bool                       { return false }
func (*preparedImport) coveredBy(storage.Permission) bool       { return false }
func (*preparedImport) rule() (perm storage.Permission, _ bool) { return perm, false }

func (p *preparedImport) describe(v *approvalView) {
	v.Kind, v.Client, v.Import = "import", p.client, p.items
}

type importArgs struct {
	Data      json.RawMessage `json:"data"`
	Replace   bool            `json:"replace"`
	CheckOnly bool            `json:"check_only"`
}

type importedView struct {
	Type       string   `json:"type"`
	Name       string   `json:"name"`
	Status     string   `json:"status"`
	StoredName string   `json:"stored_name,omitempty"`
	Error      string   `json:"error,omitempty"`
	Missing    []string `json:"methods_not_on_server,omitempty"`
}

func (t *tools) importFlows(ctx context.Context, req *mcp.CallToolRequest, args importArgs) (any, error) {
	if t.approve.isPaused() {
		return nil, errPaused
	}
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return nil, err
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(args.Data, &data); err != nil {
		return nil, toolErrorf("invalid_request", "data must be an object in the format of grpcui's export files.")
	}
	in := storage.FlowImport{Replace: args.Replace}
	ignored := []string{}
	for key, raw := range data {
		var err error
		switch key {
		case "grpcui":
			if string(raw) != "1" {
				return nil, toolErrorf("invalid_request", "This version of grpcui only reads files with \"grpcui\": 1.")
			}
		case "exportedAt":
		case "passkeyFlows":
			err = json.Unmarshal(raw, &in.PasskeyFlows)
		case "rpcFlows":
			err = json.Unmarshal(raw, &in.RPCFlows)
		default:
			ignored = append(ignored, key)
		}
		if err != nil {
			return nil, toolErrorf("invalid_request", "%s must be a list.", key)
		}
	}
	slices.Sort(ignored)
	raws := slices.Concat(in.PasskeyFlows, in.RPCFlows)
	if len(raws) == 0 {
		return nil, toolErrorf("invalid_request", "There is nothing to import: data has neither passkeyFlows nor rpcFlows.")
	}
	if len(raws) > maxImport {
		return nil, toolErrorf("invalid_request", "At most %d flows can be imported at once.", maxImport)
	}

	plan, err := t.library.ImportFlows(ctx, in, true, nil)
	if err != nil {
		return nil, err
	}
	reply := func(imported bool) any {
		list := []importedView{}
		for i, f := range plan {
			v := importedView{Type: f.Type, Name: f.Name, Status: f.Status, Error: f.Error}
			if f.Stored != f.Name {
				v.StoredName = f.Stored
			}
			for _, m := range importedMethods(raws[i]) {
				if _, err := t.prepare.findMethod(m); err != nil {
					v.Missing = append(v.Missing, m)
				}
			}
			list = append(list, v)
		}
		out := map[string]any{"imported": imported, "flows": list}
		if len(ignored) > 0 {
			out["ignored"] = ignored
		}
		return out
	}
	if slices.ContainsFunc(plan, func(f storage.ImportedFlow) bool { return f.Status == storage.ImportInvalid }) || args.CheckOnly {
		return reply(false), nil
	}
	p := &preparedImport{client: sessionClient(req.Session)}
	for i, f := range plan {
		if f.Status == storage.ImportSkipped {
			continue
		}
		before := f.Before
		if f.Type == typePasskey {
			_, before, _ = strings.Cut(before, " ") // its kind
		}
		if before != "" {
			before = indent(json.RawMessage(before))
		}
		p.items = append(p.items, importView{Type: f.Type, Name: f.Name, StoredName: f.Stored, Status: f.Status,
			Methods: importedMethods(raws[i]), Definition: indent(raws[i]), Before: before})
	}
	if len(p.items) == 0 {
		return reply(false), nil // all there already
	}
	stop := reportProgress(ctx, req, waitingForUser)
	_, err = t.approve.ask(ctx, p)
	stop()
	if err != nil {
		return nil, err
	}
	if t.approve.isPaused() {
		return nil, errPaused
	}
	if _, err := t.library.ImportFlows(ctx, in, false, plan); errors.Is(err, storage.ErrFlowsChanged) {
		return nil, toolErrorf("flows_changed", "The user's flows changed meanwhile, so nothing was imported. Try again.")
	} else if err != nil {
		return nil, err
	}
	return reply(true), nil
}

// importedMethods returns the methods that a flow in an import calls itself.
func importedMethods(raw json.RawMessage) []string {
	var f struct {
		Flow struct {
			Begin, Finish flows.Call
			Steps         []flows.Step
		}
	}
	_ = json.Unmarshal(raw, &f)
	out := []string{}
	add := func(c flows.Call) {
		if n := c.FullName(); n != "/" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	add(f.Flow.Begin)
	add(f.Flow.Finish)
	for _, st := range f.Flow.Steps {
		if st.Type == "rpc" {
			add(st.Call)
		}
	}
	return out
}

type exportArgs struct {
	Flows []string `json:"flows"`
}

func (t *tools) exportFlows(ctx context.Context, _ *mcp.CallToolRequest, args exportArgs) (any, error) {
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return nil, err
	}
	all, err := t.readFlows(ctx)
	if err != nil {
		return nil, err
	}
	for _, name := range args.Flows {
		if !slices.ContainsFunc(all, func(f *flowDef) bool { return f.name == name }) {
			return nil, toolErrorf("unknown_flow", "There is no flow %s. Use list_flows.", brief(name))
		}
	}
	needed := map[int64]bool{}
	hidden := []string{}
	rpcs, pks := []any{}, []any{}
	size := 0
	add := func(list *[]any, f *flowDef, item map[string]any) error {
		var body any
		dec := json.NewDecoder(strings.NewReader(string(f.raw)))
		dec.UseNumber()
		if err := dec.Decode(&body); err != nil {
			return err
		}
		m, _ := body.(map[string]any)
		steps, _ := m["steps"].([]any)
		for i, st := range steps {
			st, _ := st.(map[string]any)
			if st == nil {
				continue
			}
			if st["type"] == "passkey" {
				if p := f.rpc.Steps[i].PasskeyFlow(f.passkeys); p != nil {
					delete(st, "passkeyFlowId")
					st["passkeyFlow"] = p.Name
				}
			}
			t.hideHeaders(st, f.name, &hidden)
		}
		for _, k := range []string{"begin", "finish"} {
			if c, ok := m[k].(map[string]any); ok {
				t.hideHeaders(c, f.name, &hidden)
			}
		}
		item["name"], item["flow"] = f.name, m
		b, err := marshal(item)
		if err != nil {
			return err
		}
		if size += len(b); size > maxResponseBytes {
			return toolErrorf("too_large", "The flows are larger than %d KB together. Ask for fewer of them by name.", maxResponseBytes/1000)
		}
		clean := t.redact.JSON(b)
		if string(clean) != string(b) && !slices.Contains(hidden, f.name) {
			hidden = append(hidden, f.name)
		}
		*list = append(*list, clean)
		return nil
	}
	for _, f := range all {
		if f.kind != typeRPC || len(args.Flows) > 0 && !slices.Contains(args.Flows, f.name) {
			continue
		}
		for _, p := range f.passkeys {
			needed[p.ID] = true
		}
		if err := add(&rpcs, f, map[string]any{}); err != nil {
			return nil, err
		}
	}
	for _, f := range all {
		if f.kind == typePasskey && (len(args.Flows) == 0 || needed[f.id] || slices.Contains(args.Flows, f.name)) {
			if err := add(&pks, f, map[string]any{"kind": f.passkey.Kind}); err != nil {
				return nil, err
			}
		}
	}
	out := map[string]any{"data": map[string]any{"grpcui": 1, "passkeyFlows": pks, "rpcFlows": rpcs}}
	if len(hidden) > 0 {
		out["note"] = "Credentials in these flows were replaced by " + hiddenLabel + " or left out. Don't import them with replace, or they would be lost."
		out["incomplete"] = hidden
	}
	return out, nil
}

// hideHeaders replaces the values of a call's headers that hold a credential.
func (t *tools) hideHeaders(call map[string]any, flow string, hidden *[]string) {
	req, _ := call["request"].(map[string]any)
	list, _ := req["metadata"].([]any)
	for _, h := range list {
		h, _ := h.(map[string]any)
		name, _ := h["name"].(string)
		value, _ := h["value"].(string)
		if t.hidesHeader(name, value) {
			h["value"] = hiddenLabel
			if !slices.Contains(*hidden, flow) {
				*hidden = append(*hidden, flow)
			}
		}
	}
}

// hidesHeader reports whether a header has a credential written in it, and
// not just as a variable.
func (t *tools) hidesHeader(name, value string) bool {
	if value == "" || !sensitive(name) {
		return false
	}
	_, rest := authScheme(name, value)
	return !isOneVariable(rest)
}

type listSavedArgs struct {
	Method string `json:"method"`
	Query  string `json:"query"`
	Limit  int    `json:"limit"`
}

type savedRequestView struct {
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Method      string            `json:"method"`
	Messages    []json.RawMessage `json:"messages"`
	Headers     []grpcui.Header   `json:"headers,omitempty"`
	Timeout     float64           `json:"timeout_seconds,omitempty"`
}

func (t *tools) listSaved(ctx context.Context, _ *mcp.CallToolRequest, args listSavedArgs) (any, error) {
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return nil, err
	}
	items, err := t.library.SavedRequests(ctx)
	if err != nil {
		return nil, err
	}
	want := strings.TrimPrefix(strings.TrimSpace(args.Method), "/")
	query := strings.ToLower(args.Query)
	limit := args.Limit
	if limit <= 0 {
		limit = 50
	}
	out := []savedRequestView{}
	total, size := 0, 0
	for _, it := range items {
		if want != "" && want != it.Service+"/"+it.Method && want != it.Service+"."+it.Method ||
			!strings.Contains(strings.ToLower(it.Name+"\n"+it.Description), query) {
			continue
		}
		total++
		var r struct {
			Timeout  float64         `json:"timeout_secs"`
			Metadata []grpcui.Header `json:"metadata"`
			Data     json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(it.Request, &r); err != nil {
			continue
		}
		if size += len(it.Request); len(out) >= limit || size > maxResponseBytes {
			continue
		}
		md, _ := t.prepare.findMethod(it.Service + "/" + it.Method)
		v := savedRequestView{Name: t.redact.String(it.Name), Description: t.redact.String(it.Description), Method: it.Service + "/" + it.Method,
			Messages: t.redact.messages(asMessages(md, r.Data)), Timeout: r.Timeout}
		for _, h := range r.Metadata {
			if t.hidesHeader(h.Name, h.Value) {
				h.Value = hiddenLabel
			}
			v.Headers = append(v.Headers, grpcui.Header{Name: t.redact.String(h.Name), Value: t.redact.String(h.Value)})
		}
		out = append(out, v)
	}
	res := map[string]any{"requests": out, "total": total}
	if total > len(out) {
		res["note"] = "Not all are shown. Use method, query or limit."
	}
	return res, nil
}

type saveRequestArgs struct {
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	Method         string            `json:"method"`
	Messages       []json.RawMessage `json:"messages"`
	Headers        []grpcui.Header   `json:"headers"`
	TimeoutSeconds float64           `json:"timeout_seconds"`
}

func (t *tools) saveRequest(ctx context.Context, req *mcp.CallToolRequest, args saveRequestArgs) (any, error) {
	if t.approve.isPaused() {
		return nil, errPaused
	}
	md, err := t.prepare.findMethod(args.Method)
	if err != nil {
		return nil, err
	}
	var data any = args.Messages
	switch {
	case md.IsClientStreaming():
		if args.Messages == nil {
			data = []json.RawMessage{}
		}
	case len(args.Messages) > 1:
		return nil, toolErrorf("invalid_request", "This method takes one message, not %d.", len(args.Messages))
	case len(args.Messages) == 1:
		data = args.Messages[0]
	default:
		data = struct{}{}
	}
	for _, h := range args.Headers {
		if reqvars.HeaderKey(h.Name) == "" {
			return nil, toolErrorf("invalid_request", "A header has no name.")
		}
	}
	service, method := splitMethod(md)
	r := map[string]any{"data": data}
	if len(args.Headers) > 0 {
		r["metadata"] = args.Headers
	}
	if args.TimeoutSeconds > 0 {
		r["timeout_secs"] = args.TimeoutSeconds
	}
	raw, err := marshal(map[string]any{"name": args.Name, "description": args.Description, "service": service, "method": method, "request": r})
	if err != nil {
		return nil, err
	}
	if err := storage.CheckSavedRequest(raw); err != nil {
		return nil, toolErrorf("invalid_request", "%v", err)
	}
	p := &preparedImport{client: sessionClient(req.Session), items: []importView{{Type: "saved", Name: strings.TrimSpace(args.Name),
		StoredName: strings.TrimSpace(args.Name), Status: storage.ImportAdded, Methods: []string{service + "/" + method}, Definition: indent(raw)}}}
	stop := reportProgress(ctx, req, waitingForUser)
	_, err = t.approve.ask(ctx, p)
	stop()
	if err != nil {
		return nil, err
	}
	status, err := t.library.SaveRequest(ctx, raw)
	if err != nil {
		return nil, err
	}
	return map[string]any{"name": strings.TrimSpace(args.Name), "method": service + "/" + method, "status": status}, nil
}

func (t *tools) reloadSchema(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (any, error) {
	if t.approve.isPaused() {
		return nil, errPaused
	}
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return nil, err
	}
	names := func() map[string]bool {
		out := map[string]bool{}
		for _, md := range t.host.Methods() {
			s, m := splitMethod(md)
			out[s+"/"+m] = true
		}
		return out
	}
	before := names()
	if err := t.host.Reload(ctx); err != nil {
		return nil, toolErrorf("reload_failed", "The schema couldn't be loaded: %s", t.redact.String(err.Error()))
	}
	now := names()
	diff := func(a, b map[string]bool) []string {
		out := []string{}
		for n := range a {
			if !b[n] && len(out) < 100 {
				out = append(out, n)
			}
		}
		slices.Sort(out)
		return out
	}
	return map[string]any{"methods": len(now), "added": diff(now, before), "removed": diff(before, now)}, nil
}

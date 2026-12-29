package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
			"check_only":{"type":"boolean","description":"Only say what would happen. The status exists means that there is one with this name, and that you can't be told whether it is the same because it has a hidden credential."}}}`),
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
	for i, raw := range raws {
		if f := &plan[i]; f.Status != storage.ImportInvalid {
			if err := checkFlow(f.Type, raw); err != nil {
				f.Status, f.Error = storage.ImportInvalid, err.Error()
			}
		}
	}
	exists, guarded, err := t.comparedFlows(ctx, plan)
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
			if guarded && exists[i] && !imported && f.Status != storage.ImportInvalid {
				v.Status, v.StoredName = "exists", ""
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
		if f.Status == storage.ImportSkipped && !guarded {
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
			Methods: append(importedMethods(raws[i]), importedUploads(raws[i])...), Definition: indent(raws[i]), Before: before})
	}
	if len(p.items) == 0 {
		return reply(false), nil // all there already
	}
	stop := reportProgress(ctx, req, says(waitingForUser))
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

// comparedFlows reports which flows of an import can be the same as a stored
// one, by name. If one of those has a credential in it that the assistant can't
// see, the import is guarded: saying that a flow is the same before the user
// has allowed the import would let the assistant check guesses.
func (t *tools) comparedFlows(ctx context.Context, plan []storage.ImportedFlow) (exists []bool, guarded bool, _ error) {
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return nil, false, err
	}
	all, unreadable, err := t.readFlows(ctx)
	if err != nil {
		return nil, false, err
	}
	exists = make([]bool, len(plan))
	for i, p := range plan {
		for _, f := range all {
			if f.kind != p.Type || !mayBeNamed(p.Name, f.name) {
				continue
			}
			exists[i] = true
			_, hides, err := t.exportFlow(f, map[string]any{})
			guarded = guarded || hides || err != nil
		}
		if slices.ContainsFunc(unreadable, func(n string) bool { return mayBeNamed(p.Name, n) }) {
			exists[i], guarded = true, true
		}
	}
	return exists, guarded, nil
}

// flowKeys are the names that the parts of a flow have.
var flowKeys = strings.Fields("name kind flow generate steps var value saveTo id type service method request data metadata timeout_secs enabled " +
	"passkeyFlowId passkeyFlow label secret choices from path labelPath valuePath extract header prefix branches when then field code error " +
	"goto end detailPath onError authenticator origin begin finish map result key enc file url headers headersFrom")

// checkFlow returns an error if grpcui can't read a flow, or if different
// parts of grpcui could read it differently: then the user would be shown
// something else than what runs.
func checkFlow(kind string, raw json.RawMessage) error {
	if err := checkKeys(raw, true); err != nil {
		return err
	}
	var err error
	if kind == typePasskey {
		err = json.Unmarshal(raw, &struct{ Flow flows.PasskeyDef }{})
	} else {
		err = json.Unmarshal(raw, &struct{ Flow flows.Flow }{})
	}
	if te := (*json.UnmarshalTypeError)(nil); errors.As(err, &te) {
		return fmt.Errorf("%s can't be a %s", strings.TrimPrefix(te.Field, "Flow."), te.Value)
	}
	return err
}

// checkKeys refuses keys that are there twice and, if names is set, those that
// Go takes for one of flowKeys and JavaScript doesn't.
func checkKeys(raw json.RawMessage, names bool) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' && raw[0] != '[' {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for dec.More() {
		key := ""
		if raw[0] == '{' {
			tok, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ = tok.(string)
			if seen[key] {
				return fmt.Errorf("it has the key %q twice in the same place", key)
			}
			seen[key] = true
			if names && !slices.Contains(flowKeys, key) {
				for _, k := range flowKeys {
					if strings.EqualFold(k, key) {
						return fmt.Errorf("the key %q must be written as %q", key, k)
					}
				}
			}
		}
		var item json.RawMessage
		if err := dec.Decode(&item); err != nil {
			return err
		}
		var err error
		switch {
		case names && (key == "map" || key == "result"):
			// its keys are paths
			var sources map[string]json.RawMessage
			if err = checkKeys(item, false); err == nil && json.Unmarshal(item, &sources) == nil {
				for _, src := range sources {
					err = errors.Join(err, checkKeys(src, true))
				}
			}
		default:
			err = checkKeys(item, names && key != "data" && key != "value")
		}
		if err != nil {
			return err
		}
	}
	return nil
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

// importedUploads says where a flow in an import uploads files.
func importedUploads(raw json.RawMessage) (out []string) {
	var f struct{ Flow flows.Flow }
	_ = json.Unmarshal(raw, &f)
	for _, st := range f.Flow.Steps {
		if st.Type == "upload" {
			out = append(out, "Uploads a file to "+st.URL)
		}
	}
	return out
}

type exportArgs struct {
	Flows []string `json:"flows"`
}

// exportFlow puts a flow in item without the credentials in it, and reports
// whether there were any.
func (t *tools) exportFlow(f *flowDef, item map[string]any) (_ json.RawMessage, hides bool, _ error) {
	var body any
	dec := json.NewDecoder(strings.NewReader(string(f.raw)))
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		return nil, false, err
	}
	m, _ := body.(map[string]any)
	steps, _ := m["steps"].([]any)
	for i, st := range steps {
		if st, _ := st.(map[string]any); st != nil && st["type"] == "passkey" {
			if p := f.rpc.Steps[i].PasskeyFlow(f.passkeys); p != nil {
				delete(st, "passkeyFlowId")
				st["passkeyFlow"] = p.Name
			}
		}
	}
	item["name"], item["flow"] = f.name, m
	before, err := marshal(item)
	if err != nil {
		return nil, false, err
	}
	for _, st := range steps {
		if st, _ := st.(map[string]any); st != nil {
			t.hideHeaders(st)
			t.hideHeaderList(st["headers"])
		}
	}
	for _, k := range []string{"begin", "finish"} {
		if c, ok := m[k].(map[string]any); ok {
			t.hideHeaders(c)
		}
	}
	hideFlowLiterals(m)
	b, err := marshal(item)
	if err != nil {
		return nil, false, err
	}
	clean := t.redact.library.JSON(b)
	return clean, string(clean) != string(before), nil
}

// mayBeNamed reports whether an import of name can be compared with the stored
// item: it has that name, or the same with a number.
func mayBeNamed(name, stored string) bool {
	return stored == name || strings.HasPrefix(stored, name+" (") && strings.HasSuffix(stored, ")")
}

func (t *tools) exportFlows(ctx context.Context, _ *mcp.CallToolRequest, args exportArgs) (any, error) {
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return nil, err
	}
	all, unreadable, err := t.readFlows(ctx)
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
		clean, hides, err := t.exportFlow(f, item)
		if err != nil {
			return err
		}
		if size += len(clean); size > maxResponseBytes {
			return toolErrorf("too_large", "The flows are larger than %d KB together. Ask for fewer of them by name.", maxResponseBytes/1000)
		}
		if hides && !slices.Contains(hidden, f.name) {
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
	for _, names := range [][]string{unreadable, hidden} {
		for i, n := range names {
			names[i] = t.redact.library.String(n)
		}
	}
	if len(unreadable) > 0 {
		out["unreadable"] = unreadable
	}
	if len(hidden) > 0 {
		out["note"] = "Credentials in these flows were replaced by " + hiddenLabel + " or left out. Don't import them with replace, or they would be lost."
		out["incomplete"] = hidden
	}
	return out, nil
}

// hideHeaders replaces the values of a call's headers that hold a credential.
func (t *tools) hideHeaders(call map[string]any) {
	req, _ := call["request"].(map[string]any)
	t.hideHeaderList(req["metadata"])
}

func (t *tools) hideHeaderList(v any) {
	list, _ := v.([]any)
	for _, h := range list {
		h, _ := h.(map[string]any)
		name, _ := h["name"].(string)
		value, _ := h["value"].(string)
		if t.hidesHeader(name, value) {
			h["value"] = hiddenLabel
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

// hideLiteral returns value, or a label if name suggests that it is a
// credential and it isn't just a variable.
func hideLiteral(name, value string) string {
	if value == "" || !sensitive(name) || isOneVariable(strings.TrimSpace(value)) {
		return value
	}
	return hiddenLabel
}

// hideFields replaces the values of fields whose names suggest a credential.
// name is that of the field v is in.
func hideFields(name string, v any) any {
	switch v := v.(type) {
	case string:
		return hideLiteral(name, v)
	case json.Number:
		if hideLiteral(name, v.String()) == hiddenLabel {
			return hiddenLabel
		}
	case []any:
		for i := range v {
			v[i] = hideFields(name, v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = hideFields(k, v[k])
		}
	}
	return v
}

func hideFieldsJSON(raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return raw
	}
	b, err := marshal(hideFields("", v))
	if err != nil {
		return raw
	}
	return b
}

// hideFlowLiterals hides credentials that are written in the definition of a
// flow. Those in headers are left to hideHeaders.
func hideFlowLiterals(flow map[string]any) {
	list := func(v any) (out []map[string]any) {
		items, _ := v.([]any)
		for _, x := range items {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	str := func(m map[string]any, key string) string { s, _ := m[key].(string); return s }
	body := func(call map[string]any) {
		if req, ok := call["request"].(map[string]any); ok && req["data"] != nil {
			req["data"] = hideFields("", req["data"])
		}
	}
	for _, g := range list(flow["generate"]) {
		if v, ok := g["value"].(string); ok {
			g["value"] = hideLiteral(str(g, "var"), v)
		}
	}
	for _, st := range list(flow["steps"]) {
		body(st)
		if u, ok := st["url"].(string); ok {
			st["url"] = reqvars.HideQuery(u)
		}
		for _, ex := range list(st["extract"]) {
			prefix := str(ex, "prefix")
			_, rest := authScheme(str(ex, "header"), prefix)
			if strings.HasSuffix(prefix, " ") && !strings.Contains(strings.TrimSpace(prefix), " ") {
				rest = "" // just "Bearer "
			}
			if hideLiteral(str(ex, "header"), rest) == hiddenLabel {
				ex["prefix"] = hiddenLabel
			}
		}
	}
	for _, k := range []string{"begin", "finish"} {
		if call, ok := flow[k].(map[string]any); ok {
			body(call)
		}
	}
	for _, k := range []string{"map", "result"} {
		sources, _ := flow[k].(map[string]any)
		for path, src := range sources {
			if src, ok := src.(map[string]any); ok && src["from"] == "value" {
				src["value"] = hideFields(path[strings.LastIndexByte(path, '.')+1:], src["value"])
			}
		}
	}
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
	red := t.redact.library
	out := []savedRequestView{}
	total, size := 0, 0
	for _, it := range items {
		if want != "" && want != it.Service+"/"+it.Method && want != it.Service+"."+it.Method ||
			// search what is shown, or a secret could be guessed bit by bit
			!strings.Contains(strings.ToLower(red.String(it.Name)+"\n"+red.String(it.Description)), query) {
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
		v := savedRequestView{Name: red.String(it.Name), Description: red.String(it.Description), Method: it.Service + "/" + it.Method,
			Messages: red.messages(asMessages(md, hideFieldsJSON(r.Data))), Timeout: r.Timeout}
		for _, h := range r.Metadata {
			if t.hidesHeader(h.Name, h.Value) {
				h.Value = hiddenLabel
			}
			v.Headers = append(v.Headers, grpcui.Header{Name: red.String(h.Name), Value: red.String(h.Value)})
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
	name := strings.TrimSpace(args.Name)
	reply := func(stored, status string) any {
		out := map[string]any{"name": name, "method": service + "/" + method, "status": status}
		if stored != name {
			out["stored_name"] = stored
		}
		return out
	}
	stored, status, err := t.library.SaveRequest(ctx, raw, true)
	if err != nil {
		return nil, err
	}
	if status == storage.ImportSkipped {
		// see comparedFlows
		if guarded, err := t.hidesInSaved(ctx, name, service, method); err != nil {
			return nil, err
		} else if !guarded {
			return reply(stored, status), nil
		}
	}
	p := &preparedImport{client: sessionClient(req.Session), items: []importView{{Type: "saved", Name: name,
		StoredName: stored, Status: status, Methods: []string{service + "/" + method}, Definition: indent(raw)}}}
	stop := reportProgress(ctx, req, says(waitingForUser))
	_, err = t.approve.ask(ctx, p)
	stop()
	if err != nil {
		return nil, err
	}
	stored, status, err = t.library.SaveRequest(ctx, raw, false)
	if err != nil {
		return nil, err
	}
	return reply(stored, status), nil
}

// hidesInSaved reports whether a saved request that one with this name is
// compared with has a credential in it that the assistant can't see.
func (t *tools) hidesInSaved(ctx context.Context, name, service, method string) (bool, error) {
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return false, err
	}
	items, err := t.library.SavedRequests(ctx)
	if err != nil {
		return false, err
	}
	for _, it := range items {
		if it.Service != service || it.Method != method || !mayBeNamed(name, it.Name) {
			continue
		}
		var r struct {
			Metadata []grpcui.Header `json:"metadata"`
			Data     json.RawMessage `json:"data"`
		}
		if json.Unmarshal(it.Request, &r) != nil {
			return true, nil
		}
		if len(r.Data) == 0 {
			r.Data = json.RawMessage("null")
		}
		v, err := decodeNumbers(r.Data)
		if err != nil {
			return true, nil
		}
		before, err := marshal(v)
		if err != nil {
			return false, err
		}
		if string(t.redact.library.JSON(hideFieldsJSON(r.Data))) != string(before) ||
			slices.ContainsFunc(r.Metadata, func(h grpcui.Header) bool {
				return t.hidesHeader(h.Name, h.Value) || t.redact.library.String(h.Name+": "+h.Value) != h.Name+": "+h.Value
			}) {
			return true, nil
		}
	}
	return false, nil
}

func decodeNumbers(raw json.RawMessage) (v any, err error) {
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	err = dec.Decode(&v)
	return v, err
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

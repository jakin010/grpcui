package mcpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jhump/protoreflect/desc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fullstorydev/grpcui"
	"github.com/fullstorydev/grpcui/internal/flows"
	"github.com/fullstorydev/grpcui/internal/reqvars"
	"github.com/fullstorydev/grpcui/internal/webauthn"
	"github.com/fullstorydev/grpcui/storage"
)

const (
	// answerWait is how long a run waits for continue_flow.
	answerWait = 30 * time.Minute
	// maxFlowReply is how many bytes of responses a reply has at most.
	maxFlowReply = 60_000
	maxOptions   = 200

	typeRPC     = "rpc"
	typePasskey = "passkey"
)

func (t *tools) registerFlowTools(s *mcp.Server) {
	yes := true
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	which := `"flow":{"type":"string","description":"The name of the flow."},
			"type":{"type":"string","enum":["rpc","passkey"],"description":"Only needed if an RPC flow and a passkey flow have the same name."},
			"id":{"type":"integer","minimum":1,"description":"Only needed if several flows have the same name. See list_flows."}`
	addTool(t, s, &mcp.Tool{
		Name: "list_flows",
		Description: "List the saved flows: series of calls, which can also ask for values and sign in with passkeys. " +
			"Give a name to see its steps.",
		Annotations: readOnly,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{` + which + `}}`),
	}, t.listFlows)
	addTool(t, s, &mcp.Tool{
		Name: "run_flow",
		Description: "Run a saved flow. The user may have to allow it in grpcui first; that covers the whole run. " +
			"It returns when the flow ends or asks for something: then go on with continue_flow.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &yes},
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["flow"],"properties":{` + which + `,
			"environment":{"type":"string","description":"An environment of your own, which the flow saves its variables in, for later runs and calls. It is made if needed. Without it, the flow uses the variables of the environment the user has selected, and what it saves is gone after the run."},
			"passkey_id":{"type":"integer","minimum":1,"description":"The passkey to sign in with, from list_passkeys. Without it you are asked if several fit."}}}`),
	}, t.runFlow)
	addTool(t, s, &mcp.Tool{
		Name:        "continue_flow",
		Description: "Answer what a run of a flow asks, or stop the run. Give exactly one of value, option, passkey_id, file, ask_user and stop.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &yes},
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["run_id"],"properties":{
			"run_id":{"type":"string"},
			"value":{"type":"string","description":"For a question without options. It is used as it is: {{name}} is not filled in."},
			"option":{"type":"integer","minimum":1,"description":"The number of the option."},
			"passkey_id":{"type":"integer","minimum":1},
			"file":{"type":"string","description":"For a question about a file: its path on the computer that grpcui runs on. Either the name of a file in the folder that the question names, or a full path. The user has to allow files outside that folder in grpcui."},
			"ask_user":{"type":"boolean","description":"For a question about a file: let the user choose one in grpcui."},
			"stop":{"type":"boolean","description":"Stop the run."}}}`),
	}, t.continueFlow)
	addTool(t, s, &mcp.Tool{
		Name:        "list_passkeys",
		Description: "List the passkeys that grpcui made and can sign in with in flows.",
		Annotations: readOnly,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{
			"rp_id":{"type":"string","description":"Only those for this site (relying party ID)."},
			"user":{"type":"string","description":"Only those of users whose name contains this, in any case."}}}`),
	}, t.listPasskeys)
}

// flowDef is a stored flow of either type.
type flowDef struct {
	kind    string // typeRPC or typePasskey
	id      int64
	name    string
	raw     json.RawMessage // its definition
	rpc     *flows.Flow     // of typeRPC
	passkey *flows.PasskeyFlow
	// passkeys are the passkey flows that it runs, each once, and their
	// definitions.
	passkeys []*flows.PasskeyFlow
	raws     []json.RawMessage
}

// readFlows returns all flows, and the names of those that can't be read.
func (t *tools) readFlows(ctx context.Context) (out []*flowDef, unreadable []string, _ error) {
	pks, rpcs, err := t.library.Flows(ctx)
	if err != nil {
		return nil, nil, err
	}
	byID := map[int64]*flowDef{}
	var all []*flows.PasskeyFlow
	for _, f := range pks {
		p := &flows.PasskeyFlow{ID: f.ID, Name: f.Name, Kind: f.Kind}
		if json.Unmarshal(f.Flow, &p.PasskeyDef) != nil {
			unreadable = append(unreadable, f.Name)
			continue
		}
		d := &flowDef{kind: typePasskey, id: f.ID, name: f.Name, raw: f.Flow, passkey: p}
		byID[f.ID] = d
		all = append(all, p)
		out = append(out, d)
	}
	for _, f := range rpcs {
		d := &flowDef{kind: typeRPC, id: f.ID, name: f.Name, raw: f.Flow, rpc: &flows.Flow{}}
		if json.Unmarshal(f.Flow, d.rpc) != nil {
			unreadable = append(unreadable, f.Name)
			continue
		}
		for i := range d.rpc.Steps {
			st := &d.rpc.Steps[i]
			if st.Type != "passkey" {
				continue
			}
			if p := st.PasskeyFlow(all); p != nil && !slices.Contains(d.passkeys, p) {
				d.passkeys = append(d.passkeys, p)
				d.raws = append(d.raws, byID[p.ID].raw)
			}
		}
		out = append(out, d)
	}
	return out, unreadable, nil
}

type whichFlow struct {
	Flow string `json:"flow"`
	Type string `json:"type"`
	ID   int64  `json:"id"`
}

func (t *tools) findFlow(ctx context.Context, w whichFlow) (*flowDef, error) {
	all, unreadable, err := t.readFlows(ctx)
	if err != nil {
		return nil, err
	}
	var found []*flowDef
	for _, f := range all {
		if f.name == strings.TrimSpace(w.Flow) && (w.Type == "" || w.Type == f.kind) && (w.ID == 0 || w.ID == f.id) {
			found = append(found, f)
		}
	}
	switch len(found) {
	case 0:
		if slices.Contains(unreadable, strings.TrimSpace(w.Flow)) {
			return nil, toolErrorf("invalid_request", "The flow %s has a part of the wrong type, so it can't be used here. The user can edit it in grpcui.", brief(w.Flow))
		}
		return nil, toolErrorf("unknown_flow", "There is no such flow %s. Use list_flows.", brief(w.Flow))
	case 1:
		return found[0], nil
	}
	return nil, toolErrorf("ambiguous_flow", "There are %d flows named %s. Give type and id too; see list_flows.", len(found), brief(w.Flow))
}

// flowCall is an RPC that a flow can call.
type flowCall struct {
	flows.Call
	passkeyFlow string                  // that it belongs to, if any
	result      map[string]flows.Source // more to put in the request, by path
	step        int                     // index, or -1 without steps
}

// calls returns the RPCs that the flow can call, in order.
func (f *flowDef) calls() (calls []flowCall) {
	add := func(p *flows.PasskeyFlow, step int) {
		calls = append(calls, flowCall{p.Begin, p.Name, nil, step}, flowCall{p.Finish, p.Name, p.Result, step})
	}
	if f.passkey != nil {
		add(f.passkey, -1)
		return calls
	}
	for i := range f.rpc.Steps {
		switch st := &f.rpc.Steps[i]; st.Type {
		case "rpc":
			calls = append(calls, flowCall{st.Call, "", nil, i})
		case "passkey":
			if p := st.PasskeyFlow(f.passkeys); p != nil {
				add(p, i)
			}
		}
	}
	return calls
}

// has reports whether the flow has a step of this type.
func (f *flowDef) has(kind string) bool {
	return f.rpc != nil && slices.ContainsFunc(f.rpc.Steps, func(st flows.Step) bool { return st.Type == kind })
}

// settled returns, for each step, the variables that earlier steps have
// certainly set by then. After a step with branches or one that may fail,
// nothing is certain, nor is a value that is in a oneof.
func (f *flowDef) settled(p *preparer) []map[string]bool {
	if f.rpc == nil {
		return nil
	}
	out := make([]map[string]bool, len(f.rpc.Steps))
	now, certain := map[string]bool{}, true
	for i := range f.rpc.Steps {
		st := &f.rpc.Steps[i]
		out[i] = maps.Clone(now)
		if certain = certain && len(st.Branches) == 0 && st.OnError != "continue"; !certain {
			continue
		}
		if st.Type == "input" {
			now[st.Var] = true
		}
		method := st.FullName()
		if pf := st.PasskeyFlow(f.passkeys); st.Type == "passkey" && pf != nil {
			method = pf.Finish.FullName()
		}
		md, _ := p.findMethod(method)
		for _, ex := range st.Extract {
			if st.Type == "input" || st.Type == "file" || ex.From == "header" || ex.From == "trailer" || md != nil && !inOneof(md.GetOutputType(), ex.Path) {
				now[ex.Var] = true
			}
		}
	}
	return out
}

// needsBrowser returns the name of a passkey flow that only a browser can
// run, or "".
func (f *flowDef) needsBrowser() string {
	for _, p := range append(slices.Clone(f.passkeys), f.passkey) {
		if p != nil && p.NeedsBrowser() {
			return p.Name
		}
	}
	return ""
}

// hash identifies all that the flow does.
func (f *flowDef) hash() string {
	h := sha256.New()
	part := func(b []byte) { _, _ = fmt.Fprintf(h, "%d:%s", len(b), b) }
	part([]byte(f.kind))
	part(f.raw)
	if f.passkey != nil {
		part([]byte(f.passkey.Kind))
	}
	for i, p := range f.passkeys {
		part([]byte(p.Name))
		part([]byte(p.Kind))
		part(f.raws[i])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// preparedFlow is a run of a flow that only needs the user's permission. The
// definitions in it are the ones that run.
type preparedFlow struct {
	client        string
	environmentID int64
	environment   string
	keeps         bool // saves variables in the environment, which is the assistant's
	def           *flowDef
	view          flowView
	uses          []string // for the permission
	permission    *storage.Permission
	passkeyID     int64
	// settings are those that the run uses: the ones the card was made with,
	// whatever changes meanwhile.
	settings *snapshot
}

// flowView is what the user is shown about a run.
type flowView struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// Changed says that the user always allowed the flow before it changed.
	Changed bool             `json:"changed"`
	Calls   []flowCallView   `json:"calls"`
	Uploads []flowUploadView `json:"uploads"`
	Asks    []string         `json:"asks"`
	// Saves are the variables it saves outside the run, and Keeps says whether
	// they are kept in the environment after it.
	Saves []string `json:"saves"`
	Keeps bool     `json:"keeps"`
	// Uses are those of generated values, lists to choose from and headers
	// that the flow adds to later calls.
	Uses []string `json:"uses"`
	// Variables are those of the assistant's environment that it uses.
	Variables []variableView `json:"variables"`
	// Passes says that later calls can send what earlier answers have.
	Passes     bool   `json:"passes"`
	Definition string `json:"definition"`
}

// flowUploadView is a step that uploads a file.
type flowUploadView struct {
	Method string   `json:"method"`
	URL    string   `json:"url"` // with variables as {{name}}
	Uses   []string `json:"uses"`
}

type flowCallView struct {
	Method      string   `json:"method"`
	PasskeyFlow string   `json:"passkeyFlow,omitempty"`
	Missing     bool     `json:"missing"` // not on this server
	Uses        []string `json:"uses"`
}

// flowService is the service of permissions for flows, of which the method is
// the flow's name. No gRPC service can have a name like it.
func flowService(kind string) string { return "flow:" + kind }

func (f *preparedFlow) covered() bool { return f.permission != nil && f.coveredBy(*f.permission) }

func (f *preparedFlow) showsValues() bool { return f.permission != nil && f.permission.ShowValues }

func (f *preparedFlow) rule() (storage.Permission, bool) {
	return storage.Permission{EnvironmentID: f.environmentID, Environment: f.environment,
		Service: flowService(f.def.kind), Method: f.def.name, Uses: f.uses}, true
}

func (f *preparedFlow) coveredBy(perm storage.Permission) bool {
	return !slices.ContainsFunc(f.uses, func(u string) bool { return !slices.Contains(perm.Uses, u) })
}

func (f *preparedFlow) describe(v *approvalView) {
	v.Kind = "flow"
	v.Client, v.EnvironmentID, v.Environment = f.client, f.environmentID, f.environment
	v.Known, v.ShowValues = f.permission != nil, f.showsValues()
	view := f.view
	v.Flow = &view
}

// prepareFlow works out all that the user is shown about a run.
func (t *tools) prepareFlow(client string, def *flowDef, s *snapshot, keeps bool, passkeyID int64) *preparedFlow {
	f := &preparedFlow{client: client, def: def, keeps: keeps, passkeyID: passkeyID, settings: s}
	f.environmentID, f.environment = s.environment()
	f.view = flowView{Name: def.name, Type: def.kind, Keeps: keeps, Calls: []flowCallView{}, Uploads: []flowUploadView{}, Asks: []string{}, Saves: []string{}, Uses: []string{},
		Variables: []variableView{}, Definition: t.definitionText(def)}

	find := s.finder()
	vars, ownVars := find.vars, find.own
	setByFlow := map[string]bool{} // variables of steps and generated ones
	extracted := map[string]bool{}
	settled := def.settled(t.prepare)
	generated := map[string]bool{}
	savedHeader := map[string]bool{} // headers that it saves for later runs
	uses := []string{"flow:" + def.hash()}
	// mentions notes the assistant's variables in a text of the flow. One that
	// the flow sets itself isn't part of the permission, or the second run
	// would ask again because of what the first one saved.
	mentions := func(text string) {
		for _, n := range reqvars.Names(text) {
			f.view.Passes = f.view.Passes || extracted[n]
			v, ok := ownVars[n]
			if !ok || generated[n] || slices.Contains(f.view.Variables, v) {
				continue
			}
			f.view.Variables = append(f.view.Variables, v)
			if !setByFlow[n] {
				uses = append(uses, "own:"+n)
			}
		}
	}

	// the headers that a step sets itself
	headerUses := func(list []flows.Header) (out []string) {
		for _, h := range list {
			if !h.On() {
				continue
			}
			mentions(h.Name + " " + h.Value)
			out = append(out, find.names(h.Name)...)
			for _, n := range vars.Text(h.Name).Secrets {
				out = append(out, find.secret(n, "header:{name}")...)
			}
			for _, n := range vars.Text(h.Value).Secrets {
				out = append(out, find.secret(n, "header:"+reqvars.HeaderKey(h.Name))...)
			}
			out = append(out, "header:"+reqvars.HeaderKey(h.Name))
		}
		return out
	}

	if def.rpc != nil {
		for i := range def.rpc.Steps {
			st := &def.rpc.Steps[i]
			if st.Type == "input" {
				setByFlow[st.Var] = true
			}
			for _, ex := range st.Extract {
				setByFlow[ex.Var], extracted[ex.Var] = true, true
			}
		}
		// these are set before the first step, so they always win
		for _, g := range def.rpc.Generate {
			mentions(g.Value)
			for _, n := range vars.Text(g.Value).Secrets {
				f.view.Uses = append(f.view.Uses, find.secret(n, "body:{{"+g.Var+"}}")...)
			}
			find.generated[g.Var] = find.names(g.Value)
			f.view.saves(g.Var, g.SaveTo)
			delete(vars, g.Var)
			delete(find.carries, g.Var)
			generated[g.Var] = true
		}
		// Those of steps may not be set yet when a call uses them, so the user's
		// secrets of the same name still count.
		for n := range setByFlow {
			if _, ok := ownVars[n]; ok && len(find.carries[n]) == 0 {
				delete(vars, n)
			}
		}
		for n := range generated {
			setByFlow[n] = true
		}
		for i := range def.rpc.Steps {
			st := &def.rpc.Steps[i]
			find.settled = settled[i]
			for _, ex := range st.Extract {
				f.view.saves(ex.Var, ex.SaveTo)
				key := reqvars.HeaderKey(ex.Header)
				if key == "" {
					continue
				}
				f.view.Passes = f.view.Passes || i < len(def.rpc.Steps)-1
				f.view.Uses = append(f.view.Uses, "header:"+key)
				if keeps && ex.SaveTo != "" && ex.SaveTo != "flow" {
					savedHeader[key] = true
				}
				mentions(ex.Header + " " + ex.Prefix)
				f.view.Uses = append(f.view.Uses, find.names(ex.Header)...)
				for _, n := range vars.Text(ex.Header).Secrets {
					f.view.Uses = append(f.view.Uses, find.secret(n, "header:{name}")...)
				}
				for _, n := range vars.Text(ex.Prefix).Secrets {
					f.view.Uses = append(f.view.Uses, find.secret(n, "header:"+key)...)
				}
			}
			switch st.Type {
			case "file":
				ask := "a file"
				if st.Label != "" {
					ask += ": " + st.Label
				}
				f.view.Asks = append(f.view.Asks, ask)
				mentions(st.Label)
				continue
			case "upload":
				v := flowUploadView{Method: st.Method, URL: st.URL, Uses: []string{}}
				if v.Method == "" {
					v.Method = "PUT"
				}
				mentions(st.URL)
				for _, n := range vars.Text(st.URL).Secrets {
					v.Uses = append(v.Uses, find.secret(n, "address:")...)
				}
				mentions(st.HeadersVariable())
				for _, n := range vars.Text(st.HeadersVariable()).Secrets {
					v.Uses = append(v.Uses, find.secret(n, "headers:")...)
				}
				v.Uses = append(v.Uses, headerUses(st.Headers)...)
				for _, u := range v.Uses {
					uses = append(uses, "in:upload "+st.URL+":"+u)
				}
				slices.Sort(v.Uses)
				v.Uses = slices.Compact(v.Uses)
				f.view.Uploads = append(f.view.Uploads, v)
				continue
			case "input":
			default:
				continue
			}
			f.view.saves(st.Var, st.SaveTo)
			ask := st.Label
			if ask == "" {
				ask = "Value for {{" + st.Var + "}}"
			}
			f.view.Asks = append(f.view.Asks, ask)
			mentions(st.Label)
			if st.Choices != nil {
				from := st.Choices.From
				if !strings.Contains(from, "{{") {
					from = "{{" + strings.TrimSpace(from) + "}}"
				}
				mentions(from)
				for _, n := range vars.Text(from).Secrets {
					f.view.Uses = append(f.view.Uses, find.secret(n, "body:{{"+st.Var+"}}")...)
				}
			}
		}
		slices.Sort(f.view.Uses)
		f.view.Uses = slices.Compact(f.view.Uses)
	}

	for _, c := range def.calls() {
		v := flowCallView{Method: c.FullName(), PasskeyFlow: c.passkeyFlow, Uses: []string{}}
		md, err := t.prepare.findMethod(v.Method)
		v.Missing = err != nil
		find.settled = nil
		if c.step >= 0 {
			find.settled = settled[c.step]
		}
		mentions(plainText(c.Data()))
		v.Uses = append(v.Uses, find.names(objectKeys(c.Data())...)...)
		res, _ := vars.JSON(c.Data())
		for _, u := range res.Secrets {
			v.Uses = append(v.Uses, find.secret(u.Name, u.Place)...)
		}
		for path, src := range c.result {
			if src.From == "" {
				continue
			}
			// the path becomes keys of the request
			mentions(path)
			v.Uses = append(v.Uses, find.names(path)...)
			for _, n := range vars.Text(path).Secrets {
				v.Uses = append(v.Uses, find.secret(n, "body:"+path)...)
			}
			if src.From != "value" {
				continue
			}
			mentions(plainText(src.Value))
			v.Uses = append(v.Uses, find.names(objectKeys(src.Value)...)...)
			res, _ := vars.JSON(src.Value)
			for _, u := range res.Secrets {
				v.Uses = append(v.Uses, find.secret(u.Name, "body:"+path)...)
			}
		}
		v.Uses = append(v.Uses, headerUses(c.Request.Metadata)...)
		for _, u := range v.Uses {
			uses = append(uses, "in:"+v.Method+":"+u)
		}
		if md != nil {
			// what the assistant's environment adds or changes
			service, method := splitMethod(md)
			for _, h := range reqvars.Resolve(s.chain(service, method)) {
				inherited := find.inherited(h, setByFlow)
				if len(inherited) > 0 {
					mentions(h.Name + " " + h.Value)
				}
				v.Uses = append(v.Uses, inherited...)
				for _, u := range inherited {
					// A header that this flow saved in an earlier run isn't a
					// new use, or the second run would ask again.
					if h.Source != fromEnvironment || !savedHeader[reqvars.HeaderKey(h.Name)] || !slices.Contains(f.view.Uses, u) {
						uses = append(uses, "in:"+v.Method+":"+u)
					}
				}
			}
		}
		slices.Sort(v.Uses)
		v.Uses = slices.Compact(v.Uses)
		if !slices.ContainsFunc(f.view.Calls, func(o flowCallView) bool {
			return o.Method == v.Method && o.PasskeyFlow == v.PasskeyFlow && slices.Equal(o.Uses, v.Uses)
		}) {
			f.view.Calls = append(f.view.Calls, v)
		}
	}

	for _, u := range f.view.Uses {
		uses = append(uses, "in:"+u)
	}
	slices.Sort(uses)
	f.uses = slices.Compact(uses)
	rule, _ := f.rule()
	hash := "flow:" + def.hash()
	for _, perm := range s.Permissions {
		if perm.Service == rule.Service && perm.Method == rule.Method {
			f.permission = &perm
		}
	}
	f.view.Changed = f.permission != nil && !slices.Contains(f.permission.Uses, hash)
	return f
}

// plainText returns the strings and keys of a JSON value, one per line, as
// they are when variables are filled in.
func plainText(raw json.RawMessage) string {
	var out strings.Builder
	_, _ = rewriteJSON(raw, false, func(s string) string {
		out.WriteString(s + "\n")
		return s
	}, func(string) (string, bool) { return "", false })
	return out.String()
}

func (v *flowView) saves(name, saveTo string) {
	if saveTo != "" && saveTo != "flow" && !slices.Contains(v.Saves, name) {
		v.Saves = append(v.Saves, name)
	}
}

// definitionText returns the JSON of a flow and its passkey flows, for the
// user.
func (t *tools) definitionText(def *flowDef) string {
	out := indent(def.raw)
	for i, p := range def.passkeys {
		out += "\n\n// Passkey flow " + p.Name + " (" + p.Kind + ")\n" + indent(def.raws[i])
	}
	return out
}

type runFlowArgs struct {
	whichFlow
	Environment string `json:"environment"`
	PasskeyID   int64  `json:"passkey_id"`
}

func (t *tools) runFlow(ctx context.Context, req *mcp.CallToolRequest, args runFlowArgs) (any, error) {
	if t.approve.isPaused() {
		return nil, errPaused
	}
	def, err := t.findFlow(ctx, args.whichFlow)
	if err != nil {
		return nil, err
	}
	if name := def.needsBrowser(); name != "" {
		return nil, toolErrorf("needs_browser", "The passkey flow %s uses the passkeys of the user's device, so only they can run it, in the grpcui page. "+
			"A flow that uses grpcui's own passkeys (authenticator \"virtual\") runs here too.", brief(name))
	}
	if def.rpc != nil && len(def.rpc.Steps) == 0 {
		return nil, toolErrorf("invalid_request", "This flow has no steps.")
	}
	if err := t.checkUploads(def); err != nil {
		return nil, err
	}
	if err := t.prepare.checkServer(); err != nil {
		return nil, err
	}
	if len(t.host.Methods()) == 0 {
		return nil, toolErrorf("no_schema", "grpcui hasn't loaded any methods yet. Try again later.")
	}

	var s *snapshot
	unused := func() {}
	if args.Environment != "" {
		var env *storage.Environment
		if env, unused, err = t.ownEnvironment(ctx, args.Environment, true); err != nil {
			return nil, err
		}
		s, err = t.prepare.snapshotIn(ctx, env.ID)
	} else {
		s, err = t.prepare.snapshot(ctx)
	}
	started := false
	defer func() {
		if !started {
			unused()
		}
	}()
	if err != nil {
		return nil, err
	}
	f := t.prepareFlow(sessionClient(req.Session), def, s, args.Environment != "", args.PasskeyID)
	stop := reportProgress(ctx, req, says(waitingForUser))
	g, err := t.approve.ask(ctx, f)
	stop()
	if err != nil {
		return nil, err
	}
	running, done, err := t.approve.follow()
	if err != nil {
		return nil, err
	}
	run := t.runs.add(&flowRun{t: t, f: f, g: g, ctx: running, answer: make(chan flows.Answer), changed: make(chan struct{}, 1)})
	started = true
	go func() {
		defer unused()
		defer done()
		run.run()
	}()
	return run.wait(ctx, req)
}

// flowRuns are the runs that haven't ended.
type flowRuns struct {
	mu   sync.Mutex
	byID map[string]*flowRun
}

func (rs *flowRuns) add(r *flowRun) *flowRun {
	r.id = rand.Text()
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.byID[r.id] = r
	return r
}

func (rs *flowRuns) get(id string) *flowRun {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.byID[id]
}

func (rs *flowRuns) remove(id string) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	delete(rs.byID, id)
}

// flowRun is a run of a flow. It is the flows.Host of the run.
type flowRun struct {
	t   *tools
	id  string
	f   *preparedFlow
	g   grant
	ctx context.Context

	answer  chan flows.Answer // taken while there is a question
	changed chan struct{}     // has room for one

	mu       sync.Mutex
	stop     error // why the run was stopped from outside
	cancel   context.CancelFunc
	steps    []flows.StepRun
	told     int // steps whose responses the assistant already got
	vars     []flows.Variable
	headers  []storage.HeaderRow // to send with the calls of this run
	question *flows.Question
	files    []*openFile
	saying   string // what it does, for progress messages
	end      *flows.End
}

var _ flows.Host = (*flowRun)(nil)

func (r *flowRun) wake() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

func (r *flowRun) run() {
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	r.mu.Lock()
	r.cancel = cancel
	stopped := r.stop != nil
	r.mu.Unlock()
	if stopped {
		cancel()
	}
	var end flows.End
	opts := flows.Options{PasskeyID: r.f.passkeyID}
	if def := r.f.def; def.passkey != nil {
		end = flows.RunPasskey(ctx, def.passkey, r, opts)
	} else {
		end = flows.Run(ctx, def.rpc, def.passkeys, r, opts)
	}
	if errors.Is(context.Cause(r.ctx), errPaused) {
		end = flows.End{Kind: flows.EndStopped, Err: &flows.Error{Safe: "The user paused the assistant, which stopped the run."}}
	}
	if r.f.def.passkey != nil || len(r.f.def.passkeys) > 0 {
		r.t.events.publish(topicLibrary)
	}
	r.mu.Lock()
	r.end = &end
	r.question = nil
	for _, o := range r.files {
		o.close()
	}
	r.files = nil
	r.mu.Unlock()
	r.t.runs.remove(r.id) // it can't be continued
	r.wake()
}

// wait returns the state of the run once it has ended or asks for something.
// If the assistant goes away, it stops the run.
func (r *flowRun) wait(ctx context.Context, req *mcp.CallToolRequest) (any, error) {
	defer reportProgress(ctx, req, func() string {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.saying != "" {
			return r.saying
		}
		return "Running the flow"
	})()
	for {
		r.mu.Lock()
		if r.end != nil || r.question != nil {
			defer r.mu.Unlock()
			return r.reply(), nil
		}
		r.mu.Unlock()
		select {
		case <-r.changed:
		case <-ctx.Done():
			r.mu.Lock()
			r.stop = errCancelled
			if r.cancel != nil {
				r.cancel()
			}
			r.mu.Unlock()
			r.t.runs.remove(r.id)
			return nil, toolErrorf("cancelled", "The run was stopped. Calls it already made are in read_history.")
		}
	}
}

type continueArgs struct {
	RunID     string  `json:"run_id"`
	Value     *string `json:"value"`
	Option    int     `json:"option"`
	PasskeyID int64   `json:"passkey_id"`
	File      string  `json:"file"`
	AskUser   bool    `json:"ask_user"`
	Stop      bool    `json:"stop"`
}

func (t *tools) continueFlow(ctx context.Context, req *mcp.CallToolRequest, args continueArgs) (any, error) {
	if t.approve.isPaused() {
		return nil, errPaused
	}
	r := t.runs.get(args.RunID)
	if r == nil {
		return nil, toolErrorf("unknown_run", "There is no such run. It has ended, or was stopped because the user paused the assistant or nobody answered for %d minutes.",
			int(answerWait.Minutes()))
	}
	r.mu.Lock()
	q := r.question
	r.mu.Unlock()
	if q == nil {
		return nil, toolErrorf("not_waiting", "The run isn't waiting for an answer.")
	}
	ans, err := args.answer(q)
	if err != nil {
		return nil, err
	}
	if q.File && !ans.Stop {
		stop := reportProgress(ctx, req, says(waitingForUser))
		ans.File, err = r.chooseFile(ctx, args.File)
		stop()
		if err != nil {
			return nil, err
		}
	}
	r.mu.Lock()
	if r.question != q {
		r.mu.Unlock()
		closeAnswer(ans)
		return nil, toolErrorf("not_waiting", "The run was answered already.")
	}
	r.question = nil
	r.mu.Unlock()
	select {
	case r.answer <- ans:
	case <-r.ctx.Done():
		closeAnswer(ans)
	}
	return r.wait(ctx, req)
}

func (args *continueArgs) answer(q *flows.Question) (flows.Answer, error) {
	given := 0
	for _, is := range []bool{args.Value != nil, args.Option != 0, args.PasskeyID != 0, args.File != "", args.AskUser, args.Stop} {
		if is {
			given++
		}
	}
	bad := func(format string, a ...any) (flows.Answer, error) {
		return flows.Answer{}, toolErrorf("invalid_request", format, a...)
	}
	switch {
	case given != 1:
		return bad("Give exactly one of value, option, passkey_id, file, ask_user and stop.")
	case args.Stop:
		return flows.Answer{Stop: true}, nil
	case q.File:
		if args.File == "" && !args.AskUser {
			return bad("Give file, the path of a file, or ask_user.")
		}
		return flows.Answer{}, nil // continueFlow opens it
	case len(q.Passkeys) > 0:
		if !slices.ContainsFunc(q.Passkeys, func(p flows.Passkey) bool { return p.ID == args.PasskeyID }) {
			return bad("Give passkey_id: the id of one of the passkeys in the question.")
		}
		return flows.Answer{PasskeyID: args.PasskeyID}, nil
	case len(q.Options) > 0:
		if args.Option < 1 || args.Option > len(q.Options) {
			return bad("Give option: a number from 1 to %d.", len(q.Options))
		}
		return flows.Answer{Option: args.Option - 1}, nil
	case args.Value == nil:
		return bad("Give value.")
	case len(*args.Value) > maxResponseBytes:
		return bad("The value is too long. At most %d bytes are allowed.", maxResponseBytes)
	}
	return flows.Answer{Text: *args.Value}, nil
}

// What follows is what the run needs; see flows.Host.

// told returns err as an error whose text can be shown.
func (r *flowRun) hostError(err error) error {
	if err == nil {
		return nil
	}
	e := r.t.toToolError("run_flow", environmentError(r.f.environment, err))
	return &flows.Error{Text: e.Message, Safe: e.Message}
}

func (r *flowRun) snapshot(ctx context.Context) (*snapshot, error) {
	// the user may have made new secrets meanwhile, which must be hidden too
	if _, err := r.t.prepare.snapshot(ctx); err != nil {
		return nil, r.hostError(err)
	}
	copied := *r.f.settings
	s := &copied
	s.own = slices.Clone(s.own)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, h := range r.headers {
		s.own = slices.DeleteFunc(s.own, func(o reqvars.Row) bool { return reqvars.HeaderKey(o.Name) == reqvars.HeaderKey(h.Name) })
		s.own = append(s.own, reqvars.Row(h))
	}
	return s, nil
}

func (r *flowRun) Vars(ctx context.Context) (reqvars.Vars, error) {
	s, err := r.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return s.vars(), nil
}

func (r *flowRun) Method(service, method string) *desc.MethodDescriptor {
	md, err := r.t.prepare.findMethod(service + "/" + method)
	if err != nil {
		return nil
	}
	return md
}

func (r *flowRun) Call(ctx context.Context, c flows.Call, data json.RawMessage, run reqvars.Vars, passkeyFlow string) flows.Reply {
	fail := func(err error) flows.Reply {
		var e *flows.Error
		if !errors.As(r.hostError(err), &e) {
			e = &flows.Error{Text: err.Error(), Safe: "grpcui couldn't do this."}
		}
		return flows.Reply{Err: e}
	}
	s, err := r.snapshot(ctx)
	if err != nil {
		var e *flows.Error
		errors.As(err, &e)
		return flows.Reply{Err: e}
	}
	s.run = run
	md, err := r.t.prepare.findMethod(c.FullName())
	if err != nil {
		return fail(err)
	}
	args := invokeArgs{Messages: []json.RawMessage{data}, TimeoutSeconds: max(c.Request.TimeoutSecs, 0)}
	for _, h := range c.Request.Metadata {
		if h.On() && reqvars.HeaderKey(h.Name) != "" {
			args.Headers = append(args.Headers, grpcui.Header{Name: h.Name, Value: h.Value})
		}
	}
	call := &preparedCall{client: r.f.client, md: md, flow: r.f.def.name, uploads: r.f.def.has("upload")}
	if err := r.t.prepare.build(s, call, args); err != nil {
		rep := fail(err)
		if passkeyFlow != "" {
			// a value of the begin response can be in it
			rep.Err.Safe = "The request doesn't fit " + md.GetInputType().GetFullyQualifiedName() + "."
		}
		rep.Missing = call.missing
		return rep
	}
	running, done, err := r.t.approve.begin(ctx)
	if err != nil {
		return fail(err)
	}
	defer done()
	ans, res := r.t.run.run(running, call, r.g)
	rep := flowReply(res)
	rep.Missing, rep.HistoryID = call.missing, ans.historyID
	switch {
	case res.Code != 0:
		rep.Message = nil
		rep.Code = codeName(res.Code)
		rep.Err = &flows.Error{Text: res.Name + ": " + res.Message, Safe: "The server answered " + rep.Code + "."}
	case rep.Message == nil:
		rep.Err = &flows.Error{Text: "The server sent no response message.", Safe: "The server sent no response message."}
	}
	return rep
}

var codeNames = []string{"OK", "CANCELLED", "UNKNOWN", "INVALID_ARGUMENT", "DEADLINE_EXCEEDED", "NOT_FOUND", "ALREADY_EXISTS",
	"PERMISSION_DENIED", "RESOURCE_EXHAUSTED", "FAILED_PRECONDITION", "ABORTED", "OUT_OF_RANGE", "UNIMPLEMENTED",
	"INTERNAL", "UNAVAILABLE", "DATA_LOSS", "UNAUTHENTICATED"}

func codeName(code uint32) string {
	if int(code) < len(codeNames) {
		return codeNames[code]
	}
	return fmt.Sprintf("CODE(%d)", code)
}

func (r *flowRun) Ask(ctx context.Context, q flows.Question) (flows.Answer, error) {
	r.mu.Lock()
	r.question = &q
	r.mu.Unlock()
	r.wake()
	late := time.NewTimer(answerWait)
	defer late.Stop()
	select {
	case a := <-r.answer:
		return r.received(ctx, q, a)
	case <-ctx.Done():
	case <-late.C:
		r.mu.Lock()
		waiting := r.question != nil
		r.question = nil
		r.mu.Unlock()
		if !waiting {
			return r.received(ctx, q, <-r.answer) // it came at the same time
		}
		r.t.runs.remove(r.id)
	}
	return flows.Answer{Stop: true}, nil
}

func (r *flowRun) SetVariable(ctx context.Context, v flows.Variable) error {
	// what the user didn't let the assistant see must not be shown by a later
	// call that uses the variable either
	label, hidden := "{{"+v.Name+"}}", v.FromResponse && !r.g.showValues
	kept, origin := v.SaveTo != "flow" && r.f.keeps, ""
	switch {
	case v.Mixed:
		origin = storage.OriginMixed
	case v.Own:
		origin = storage.OriginAssistant
	}
	// One that is only hidden and gone after the run, whose answers don't show
	// it anyway, can be anything. Later answers shouldn't miss it.
	if v.Secret || hidden && kept {
		r.t.redact.addVariable(v.Value, label, origin)
	}
	v.Secret = v.Secret || hidden
	if kept {
		// Also if it is a secret that the server sent back. The assistant must
		// not learn that of its own text.
		secret := v.Secret || v.Mixed || !v.Own && r.t.redact.library.String(v.Value) != v.Value
		if err := r.t.library.SetAssistantVariable(ctx, r.f.environmentID, v.Name, v.Value, secret, origin); err != nil {
			return r.hostError(err)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.vars = append(slices.DeleteFunc(r.vars, func(o flows.Variable) bool { return o.Name == v.Name }), v)
	return nil
}

func (r *flowRun) SetHeader(ctx context.Context, name, value string, v flows.Variable) error {
	if v.SaveTo != "flow" && r.f.keeps {
		if err := r.t.library.SetAssistantHeader(ctx, r.f.environmentID, name, value); err != nil {
			return r.hostError(err)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.headers = storage.SetHeader(r.headers, name, value)
	return nil
}

func (r *flowRun) StepChanged(s flows.StepRun) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := len(r.steps); n > 0 && r.steps[n-1].Run == s.Run {
		r.steps[n-1] = s
		return
	}
	r.steps = append(r.steps, s)
}

func toFlowPasskey(p storage.Passkey) flows.Passkey {
	out := flows.Passkey{ID: p.ID, RPID: p.RPID, UserName: p.UserName, CredentialID: p.CredentialID, LastUsed: p.CreatedAt}
	if p.LastUsedAt != nil {
		out.LastUsed = *p.LastUsedAt
	}
	return out
}

// usable reports whether grpcui can sign in with a passkey itself.
func usable(p storage.Passkey) bool { return p.Kind == "virtual" && p.Status == "confirmed" }

func (r *flowRun) Passkeys(ctx context.Context, rpID string) ([]flows.Passkey, error) {
	all, err := r.t.library.Passkeys(ctx)
	if err != nil {
		return nil, r.hostError(err)
	}
	var out []flows.Passkey
	for _, p := range all {
		if usable(p) && p.RPID == rpID {
			out = append(out, toFlowPasskey(p))
		}
	}
	slices.SortStableFunc(out, func(a, b flows.Passkey) int { return strings.Compare(b.LastUsed, a.LastUsed) })
	return out, nil
}

func (r *flowRun) passkeyError(err error) error {
	if storage.PasskeyProblem(err) {
		return &flows.Error{Text: err.Error(), Safe: "grpcui can't use a passkey with the options of this flow."}
	}
	return r.hostError(err)
}

func (r *flowRun) CreatePasskey(ctx context.Context, options json.RawMessage, origin string) (flows.Passkey, json.RawMessage, error) {
	var opts webauthn.CreationOptions
	if err := json.Unmarshal(options, &opts); err != nil {
		return flows.Passkey{}, nil, &flows.Error{Text: "The passkey options aren't valid: " + err.Error(), Safe: "The passkey options aren't valid."}
	}
	p, cred, err := r.t.library.CreatePasskey(ctx, opts, origin)
	if err != nil {
		return flows.Passkey{}, nil, r.passkeyError(err)
	}
	return toFlowPasskey(p), cred, nil
}

func (r *flowRun) Sign(ctx context.Context, options json.RawMessage, origin string, id int64) (flows.Passkey, json.RawMessage, error) {
	var opts webauthn.RequestOptions
	if err := json.Unmarshal(options, &opts); err != nil {
		return flows.Passkey{}, nil, &flows.Error{Text: "The passkey options aren't valid: " + err.Error(), Safe: "The passkey options aren't valid."}
	}
	p, cred, err := r.t.library.SignWithPasskey(ctx, opts, origin, id)
	if err != nil {
		return flows.Passkey{}, nil, r.passkeyError(err)
	}
	return toFlowPasskey(p), cred, nil
}

func (r *flowRun) ConfirmPasskey(ctx context.Context, id int64) error {
	_, err := r.t.library.ConfirmPasskey(ctx, id)
	return r.hostError(err)
}

func (r *flowRun) DiscardPasskey(ctx context.Context, id int64) error {
	return r.hostError(r.t.library.DiscardPasskey(ctx, id))
}

// ----- what the assistant is told -----

type flowReplyView struct {
	RunID        string             `json:"run_id,omitempty"` // while it waits
	Flow         string             `json:"flow"`
	Environment  *string            `json:"environment"`
	Status       string             `json:"status"`
	Outcome      string             `json:"outcome,omitempty"`
	Detail       string             `json:"detail,omitempty"`
	Error        string             `json:"error,omitempty"`
	FailedSteps  int                `json:"failed_steps,omitempty"`
	Question     *questionView      `json:"question,omitempty"`
	Steps        []stepView         `json:"steps"`
	Variables    []flowVariableView `json:"variables"`
	ValuesHidden bool               `json:"values_hidden"`
	Note         string             `json:"note,omitempty"`
}

type questionView struct {
	Step     int           `json:"step"`
	StepID   string        `json:"step_id,omitempty"`
	Variable string        `json:"variable,omitempty"`
	Label    string        `json:"label"`
	File     *fileQuestion `json:"file,omitempty"`
	Secret   bool          `json:"secret,omitempty"`
	Options  []optionView  `json:"options,omitempty"`
	Passkeys []passkeyView `json:"passkeys,omitempty"`
	Answer   string        `json:"answer_with"`
	More     int           `json:"more_options,omitempty"`
}

type optionView struct {
	Option int    `json:"option"`
	Label  string `json:"label,omitempty"`
	Value  string `json:"value,omitempty"`
}

type stepView struct {
	Step       int               `json:"step"`
	ID         string            `json:"id,omitempty"`
	Title      string            `json:"title"`
	Status     string            `json:"status"`
	At         string            `json:"at,omitempty"` // part of a passkey flow where it failed
	Code       string            `json:"code,omitempty"`
	Error      string            `json:"error,omitempty"`
	KeptGoing  bool              `json:"kept_going,omitempty"`
	Result     []string          `json:"result,omitempty"`
	Then       string            `json:"then,omitempty"`
	Saved      []string          `json:"saved,omitempty"`
	Undefined  []string          `json:"undefined_variables,omitempty"`
	Passkey    *passkeyView      `json:"passkey,omitempty"`
	Fields     []flows.Violation `json:"field_errors,omitempty"`
	HistoryIDs []int64           `json:"history_ids,omitempty"`
	Response   json.RawMessage   `json:"response,omitempty"`
}

type flowVariableView struct {
	Name    string  `json:"name"`
	Value   *string `json:"value,omitempty"`
	Hidden  bool    `json:"hidden,omitempty"`
	SavedIn string  `json:"saved_in,omitempty"`
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// flowRedactor is the redactor for the replies of a run. In flows that upload
// files, addresses are credentials.
type flowRedactor struct {
	*redactor
	uploads bool
}

func (r *flowRun) redactor() flowRedactor {
	return flowRedactor{r.t.redact, r.f.def.has("upload")}
}

func (r flowRedactor) String(s string) string {
	if s = r.redactor.String(s); r.uploads {
		s = hideAddresses(s)
	}
	return s
}

func (r flowRedactor) JSON(raw json.RawMessage) json.RawMessage {
	if raw = r.redactor.JSON(raw); r.uploads {
		raw = hideAddressesJSON(raw)
	}
	return raw
}

// reply describes the state of the run. mu must be held.
func (r *flowRun) reply() *flowReplyView {
	values := r.g.showValues
	red := r.redactor()
	errorText := func(e *flows.Error) string {
		if values && e.Text != "" {
			return cut(red.String(e.Text), 4000)
		}
		return red.String(e.Safe)
	}
	v := &flowReplyView{Flow: r.f.def.name, Steps: []stepView{}, Variables: []flowVariableView{}, ValuesHidden: !values}
	if r.f.environment != "" {
		v.Environment = &r.f.environment
	}
	if !values {
		v.Note = "The user hasn't allowed you to see response values of this flow. Don't run it again just to see them."
	}
	if q := r.question; q != nil {
		v.RunID, v.Status, v.Question = r.id, "waiting", r.questionView(q)
	} else {
		v.Status, v.FailedSteps = r.end.Kind, r.end.FailedSteps
		v.Outcome = red.String(r.end.Label)
		if values && !r.end.OwnDetail {
			v.Detail = cut(red.String(r.end.Detail), 4000)
		}
		if r.end.Err != nil {
			v.Error = errorText(r.end.Err)
		}
	}

	room := maxFlowReply
	for i, s := range r.steps {
		x := stepView{
			Step: s.Number, ID: s.ID, Title: red.String(s.Title), Status: s.State, Code: s.Code, KeptGoing: s.KeptGoing,
			Result: s.Cases, Saved: s.Saved, Undefined: s.Undefined, HistoryIDs: s.HistoryIDs,
		}
		if s.State == flows.StepRunning {
			x.Status = "waiting"
			if r.question == nil {
				x.Status = flows.StepStopped
			}
		}
		if s.Err != nil {
			x.Error, x.At = errorText(s.Err), s.Part
		}
		if s.Branch != "" {
			x.Then = "Because " + s.Branch + ", the flow ended here."
			if s.NextStep > 0 {
				x.Then = fmt.Sprintf("Because %s, it went to step %d.", s.Branch, s.NextStep)
			}
			x.Then = red.String(x.Then)
		}
		if s.Passkey != nil {
			p := passkeyView{ID: s.Passkey.ID}
			if values { // the server may have chosen the names
				p = r.t.passkeyView(*s.Passkey)
			}
			x.Passkey = &p
		}
		if values {
			if b, err := marshal(s.Violations); err == nil && len(s.Violations) > 0 {
				_ = json.Unmarshal(red.JSON(b), &x.Fields)
			}
			// the others are in the replies before this one
			if s.Response != nil && i >= r.told && s.Type != "input" {
				if raw := red.JSON(s.Response); len(raw) <= room {
					x.Response = raw
					room -= len(raw)
				} else {
					v.Note = "Some responses are left out because they are large. Use read_history with their history_ids."
				}
			}
		}
		v.Steps = append(v.Steps, x)
	}
	if r.question != nil {
		r.told = max(len(r.steps)-1, 0)
	} else {
		r.told = len(r.steps)
	}

	for _, x := range r.vars {
		o := flowVariableView{Name: x.Name}
		if o.Hidden = x.Secret || x.Mixed || x.FromResponse && !values; !o.Hidden {
			s := cut(x.Value, 500)
			if !x.Own {
				s = cut(red.String(x.Value), 500)
			}
			o.Value = &s
		}
		if x.SaveTo != "flow" && r.f.keeps {
			o.SavedIn = r.f.environment
		}
		v.Variables = append(v.Variables, o)
	}
	return v
}

func (r *flowRun) questionView(q *flows.Question) *questionView {
	red := r.redactor()
	out := &questionView{Step: q.Step, StepID: q.StepID, Variable: q.Var, Secret: q.Secret, Answer: "value", Label: red.String(q.SharedLabel)}
	if !r.g.showValues && q.SafeLabel != "" {
		out.Label = red.String(q.SafeLabel)
	}
	if q.File {
		out.Answer, out.File = "file", r.t.fileQuestion()
	}
	for _, p := range q.Passkeys {
		out.Answer = "passkey_id"
		out.Passkeys = append(out.Passkeys, r.t.passkeyView(p))
	}
	for i, o := range q.Options {
		out.Answer = "option"
		if i >= maxOptions {
			out.More = len(q.Options) - i
			break
		}
		x := optionView{Option: i + 1}
		switch {
		case !r.g.showValues || q.SecretOptions || q.MixedOptions:
		case q.OwnOptions:
			x.Label, x.Value = cut(o.Label, 500), cut(o.Value, 500)
		default:
			x.Label, x.Value = cut(red.String(o.Label), 500), cut(red.String(o.Value), 500)
		}
		out.Options = append(out.Options, x)
	}
	return out
}

type passkeyView struct {
	ID       int64  `json:"id"`
	RPID     string `json:"rp_id,omitempty"`
	User     string `json:"user,omitempty"`
	LastUsed string `json:"last_used,omitempty"`
}

func (t *tools) passkeyView(p flows.Passkey) passkeyView {
	return passkeyView{ID: p.ID, RPID: t.redact.String(p.RPID), User: t.redact.String(p.UserName), LastUsed: p.LastUsed}
}

type listPasskeysArgs struct {
	RPID string `json:"rp_id"`
	User string `json:"user"`
}

func (t *tools) listPasskeys(ctx context.Context, _ *mcp.CallToolRequest, args listPasskeysArgs) (any, error) {
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return nil, err
	}
	all, err := t.library.Passkeys(ctx)
	if err != nil {
		return nil, err
	}
	out := []passkeyView{}
	for _, p := range all {
		// search what is shown, or a secret could be guessed bit by bit
		v := t.passkeyView(toFlowPasskey(p))
		if usable(p) && (args.RPID == "" || v.RPID == args.RPID) && strings.Contains(strings.ToLower(v.User), strings.ToLower(args.User)) {
			out = append(out, v)
		}
	}
	return map[string]any{"passkeys": out}, nil
}

type listedFlow struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	ID      int64    `json:"id"`
	Kind    string   `json:"kind,omitempty"` // of passkey flows
	Steps   int      `json:"step_count,omitempty"`
	Methods []string `json:"methods"`
	Browser bool     `json:"needs_browser,omitempty"`
}

type flowDetails struct {
	listedFlow
	Generated    []map[string]string `json:"generated,omitempty"`
	StepList     []map[string]any    `json:"steps,omitempty"`
	PasskeyFlows []string            `json:"passkey_flows,omitempty"`
	Missing      []string            `json:"methods_not_on_server,omitempty"`
	Origin       string              `json:"origin,omitempty"`
}

func (f *flowDef) listed() listedFlow {
	l := listedFlow{Name: f.name, Type: f.kind, ID: f.id, Methods: []string{}, Browser: f.needsBrowser() != ""}
	if f.passkey != nil {
		l.Kind = f.passkey.Kind
	} else {
		l.Steps = len(f.rpc.Steps)
	}
	for _, c := range f.calls() {
		if n := c.FullName(); !slices.Contains(l.Methods, n) {
			l.Methods = append(l.Methods, n)
		}
	}
	return l
}

func (t *tools) listFlows(ctx context.Context, _ *mcp.CallToolRequest, args whichFlow) (any, error) {
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return nil, err
	}
	if args.Flow == "" {
		all, unreadable, err := t.readFlows(ctx)
		if err != nil {
			return nil, err
		}
		out := []listedFlow{}
		for _, f := range all {
			if (args.Type == "" || args.Type == f.kind) && (args.ID == 0 || args.ID == f.id) {
				out = append(out, f.listed())
			}
		}
		res := map[string]any{"flows": out}
		if len(unreadable) > 0 {
			res["unreadable"] = unreadable
		}
		return t.redacted(res)
	}
	f, err := t.findFlow(ctx, args)
	if err != nil {
		return nil, err
	}
	d := flowDetails{listedFlow: f.listed()}
	for _, m := range d.Methods {
		if _, err := t.prepare.findMethod(m); err != nil {
			d.Missing = append(d.Missing, m)
		}
	}
	if f.passkey != nil {
		d.Origin = f.passkey.Origin
		return t.redacted(d)
	}
	for _, p := range f.passkeys {
		d.PasskeyFlows = append(d.PasskeyFlows, p.Name)
	}
	for _, g := range f.rpc.Generate {
		d.Generated = append(d.Generated, map[string]string{"variable": g.Var, "value": hideLiteral(g.Var, g.Value)})
	}
	for i := range f.rpc.Steps {
		d.StepList = append(d.StepList, describeStep(f, i))
	}
	return t.redacted(d)
}

// describeStep describes a step without its request, which export_flows has.
func describeStep(f *flowDef, i int) map[string]any {
	st := &f.rpc.Steps[i]
	out := map[string]any{"step": i + 1, "type": st.Type}
	set := func(key, v string) {
		if v != "" {
			out[key] = v
		}
	}
	set("id", st.ID)
	set("name", st.Name)
	var saves []string
	switch st.Type {
	case "rpc":
		out["method"] = st.FullName()
	case "passkey":
		out["passkey_flow"] = nil
		if p := st.PasskeyFlow(f.passkeys); p != nil {
			out["passkey_flow"], out["kind"] = p.Name, p.Kind
		}
	case "file":
		set("label", st.Label)
	case "upload":
		out["method"], out["url"] = st.Method, reqvars.HideQuery(st.URL)
		if st.Method == "" {
			out["method"] = "PUT"
		}
		out["file_from_step"] = f.rpc.FileStep(st) + 1
		headers := []string{}
		for _, h := range st.Headers {
			if h.On() {
				headers = append(headers, h.Name)
			}
		}
		if len(headers) > 0 {
			out["headers"] = headers
		}
		set("headers_from", st.HeadersFrom)
	case "input":
		set("label", st.Label)
		saves = append(saves, st.Var)
		out["secret"] = st.Secret
		out["choose_from_list"] = st.Choices != nil
	}
	for _, ex := range st.Extract {
		saves = append(saves, ex.Var)
	}
	if saves != nil {
		out["saves"] = saves
	}
	var branches []string
	for _, b := range st.Branches {
		when := "it fails"
		if b.When.Code != "" {
			when = "it fails with " + strings.ToUpper(b.When.Code)
		} else if b.When.Field != "" {
			when = "the response has " + b.When.Field
		}
		then := "end: " + b.Then.End
		if b.Then.Label != "" {
			then += " (" + b.Then.Label + ")"
		}
		if b.Then.Goto != "" {
			then = "go to step " + b.Then.Goto
			if j := slices.IndexFunc(f.rpc.Steps, func(s flows.Step) bool { return s.ID == b.Then.Goto }); j >= 0 {
				then = fmt.Sprintf("go to step %d", j+1)
			}
		}
		branches = append(branches, "if "+when+", "+then)
	}
	if branches != nil {
		out["branches"] = branches
	}
	if st.OnError == "continue" {
		out["keeps_going_if_it_fails"] = true
	}
	return out
}

// redacted returns v, which is about the user's flows, as JSON with known
// secrets replaced. Its numbers are grpcui's own.
func (t *tools) redacted(v any) (any, error) {
	b, err := marshal(v)
	if err != nil {
		return nil, err
	}
	return rewriteJSON(b, false, t.redact.library.String, func(string) (string, bool) { return "", false })
}

package mcpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
		Description: "Answer what a run of a flow asks, or stop the run. Give exactly one of value, option, passkey_id and stop.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &yes},
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["run_id"],"properties":{
			"run_id":{"type":"string"},
			"value":{"type":"string","description":"For a question without options. It is used as it is: {{name}} is not filled in."},
			"option":{"type":"integer","minimum":1,"description":"The number of the option."},
			"passkey_id":{"type":"integer","minimum":1},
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

// readFlows returns all flows. Those that can't be read are left out.
func (t *tools) readFlows(ctx context.Context) ([]*flowDef, error) {
	pks, rpcs, err := t.library.Flows(ctx)
	if err != nil {
		return nil, err
	}
	var out []*flowDef
	byID := map[int64]*flowDef{}
	var all []*flows.PasskeyFlow
	for _, f := range pks {
		p := &flows.PasskeyFlow{ID: f.ID, Name: f.Name, Kind: f.Kind}
		if json.Unmarshal(f.Flow, &p.PasskeyDef) != nil {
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
	return out, nil
}

type whichFlow struct {
	Flow string `json:"flow"`
	Type string `json:"type"`
	ID   int64  `json:"id"`
}

func (t *tools) findFlow(ctx context.Context, w whichFlow) (*flowDef, error) {
	all, err := t.readFlows(ctx)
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
		return nil, toolErrorf("unknown_flow", "There is no such flow %s. Use list_flows.", brief(w.Flow))
	case 1:
		return found[0], nil
	}
	return nil, toolErrorf("ambiguous_flow", "There are %d flows named %s. Give type and id too; see list_flows.", len(found), brief(w.Flow))
}

// calls returns the RPCs that the flow can call, in order, with the name of
// the passkey flow each belongs to, if any.
func (f *flowDef) calls() (calls []flows.Call, passkeyFlow []string) {
	add := func(p *flows.PasskeyFlow) {
		calls = append(calls, p.Begin, p.Finish)
		passkeyFlow = append(passkeyFlow, p.Name, p.Name)
	}
	if f.passkey != nil {
		add(f.passkey)
		return calls, passkeyFlow
	}
	for i := range f.rpc.Steps {
		switch st := &f.rpc.Steps[i]; st.Type {
		case "rpc":
			calls = append(calls, st.Call)
			passkeyFlow = append(passkeyFlow, "")
		case "passkey":
			if p := st.PasskeyFlow(f.passkeys); p != nil {
				add(p)
			}
		}
	}
	return calls, passkeyFlow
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
}

// flowView is what the user is shown about a run.
type flowView struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// Changed says that the user always allowed the flow before it changed.
	Changed bool           `json:"changed"`
	Calls   []flowCallView `json:"calls"`
	Asks    []string       `json:"asks"`
	// Saves are the variables it saves outside the run, and Keeps says whether
	// they are kept in the environment after it.
	Saves []string `json:"saves"`
	Keeps bool     `json:"keeps"`
	// Generated are uses of secrets in generated values.
	Uses       []string `json:"uses"`
	Definition string   `json:"definition"`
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
	f := &preparedFlow{client: client, def: def, keeps: keeps, passkeyID: passkeyID}
	f.environmentID, f.environment = s.environment()
	f.view = flowView{Name: def.name, Type: def.kind, Keeps: keeps, Calls: []flowCallView{}, Asks: []string{}, Saves: []string{}, Uses: []string{},
		Definition: t.definitionText(def)}

	// variables that the flow sets itself aren't those of the user
	vars := s.vars()
	if def.rpc != nil {
		for _, g := range def.rpc.Generate {
			for _, n := range vars.Text(g.Value).Secrets {
				f.view.Uses = append(f.view.Uses, "secret:"+n+"@body:{{"+g.Var+"}}")
			}
			f.view.saves(g.Var, g.SaveTo)
		}
		for _, g := range def.rpc.Generate {
			delete(vars, g.Var)
		}
		for i := range def.rpc.Steps {
			st := &def.rpc.Steps[i]
			for _, ex := range st.Extract {
				delete(vars, ex.Var)
				f.view.saves(ex.Var, ex.SaveTo)
			}
			if st.Type != "input" {
				continue
			}
			delete(vars, st.Var)
			f.view.saves(st.Var, st.SaveTo)
			ask := st.Label
			if ask == "" {
				ask = "Value for {{" + st.Var + "}}"
			}
			f.view.Asks = append(f.view.Asks, ask)
		}
	}
	calls, passkeyFlow := def.calls()
	for i, c := range calls {
		v := flowCallView{Method: c.FullName(), PasskeyFlow: passkeyFlow[i], Uses: []string{}}
		_, err := t.prepare.findMethod(v.Method)
		v.Missing = err != nil
		res, _ := vars.JSON(c.Data())
		for _, u := range res.Secrets {
			v.Uses = append(v.Uses, "secret:"+u.Name+"@"+u.Place)
		}
		for _, h := range c.Request.Metadata {
			if !h.On() {
				continue
			}
			for _, n := range vars.Text(h.Name).Secrets {
				v.Uses = append(v.Uses, "secret:"+n+"@header:{name}")
			}
			for _, n := range vars.Text(h.Value).Secrets {
				v.Uses = append(v.Uses, "secret:"+n+"@header:"+reqvars.HeaderKey(h.Name))
			}
			v.Uses = append(v.Uses, "header:"+reqvars.HeaderKey(h.Name))
		}
		slices.Sort(v.Uses)
		v.Uses = slices.Compact(v.Uses)
		if !slices.ContainsFunc(f.view.Calls, func(o flowCallView) bool {
			return o.Method == v.Method && o.PasskeyFlow == v.PasskeyFlow && slices.Equal(o.Uses, v.Uses)
		}) {
			f.view.Calls = append(f.view.Calls, v)
		}
	}

	f.uses = append(f.uses, "flow:"+def.hash())
	for _, u := range f.view.Uses {
		f.uses = append(f.uses, "in:"+u)
	}
	for _, c := range f.view.Calls {
		for _, u := range c.Uses {
			f.uses = append(f.uses, "in:"+c.Method+":"+u)
		}
	}
	slices.Sort(f.uses)
	f.uses = slices.Compact(f.uses)
	rule, _ := f.rule()
	for _, perm := range s.Permissions {
		if perm.Service == rule.Service && perm.Method == rule.Method {
			f.permission = &perm
		}
	}
	f.view.Changed = f.permission != nil && !f.covered()
	return f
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
	stop := reportProgress(ctx, req, waitingForUser)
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
	r.mu.Unlock()
	r.t.runs.remove(r.id) // it can't be continued
	r.wake()
}

// wait returns the state of the run once it has ended or asks for something.
// If the assistant goes away, it stops the run.
func (r *flowRun) wait(ctx context.Context, req *mcp.CallToolRequest) (any, error) {
	defer reportProgress(ctx, req, "Running the flow")()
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
	r.mu.Lock()
	if r.question != q {
		r.mu.Unlock()
		return nil, toolErrorf("not_waiting", "The run was answered already.")
	}
	r.question = nil
	r.mu.Unlock()
	select {
	case r.answer <- ans:
	case <-r.ctx.Done():
	}
	return r.wait(ctx, req)
}

func (args *continueArgs) answer(q *flows.Question) (flows.Answer, error) {
	given := 0
	for _, is := range []bool{args.Value != nil, args.Option != 0, args.PasskeyID != 0, args.Stop} {
		if is {
			given++
		}
	}
	bad := func(format string, a ...any) (flows.Answer, error) {
		return flows.Answer{}, toolErrorf("invalid_request", format, a...)
	}
	switch {
	case given != 1:
		return bad("Give exactly one of value, option, passkey_id and stop.")
	case args.Stop:
		return flows.Answer{Stop: true}, nil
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
	s, err := r.t.prepare.snapshotIn(ctx, r.f.environmentID)
	if err != nil {
		return nil, r.hostError(err)
	}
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
	call := &preparedCall{client: r.f.client, md: md, flow: r.f.def.name}
	if err := r.t.prepare.build(s, call, args); err != nil {
		rep := fail(err)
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
		return a, nil
	case <-ctx.Done():
	case <-late.C:
		r.mu.Lock()
		waiting := r.question != nil
		r.question = nil
		r.mu.Unlock()
		if !waiting {
			return <-r.answer, nil // it came at the same time
		}
		r.t.runs.remove(r.id)
	}
	return flows.Answer{Stop: true}, nil
}

func (r *flowRun) SetVariable(ctx context.Context, v flows.Variable) error {
	if v.Secret {
		r.t.redact.addSecret(v.Value, "{{"+v.Name+"}}")
	}
	if v.SaveTo != "flow" && r.f.keeps {
		if err := r.t.library.SetAssistantVariable(ctx, r.f.environmentID, v.Name, v.Value, v.Secret); err != nil {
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
		return &flows.Error{Text: err.Error(), Safe: err.Error()}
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

// reply describes the state of the run. mu must be held.
func (r *flowRun) reply() *flowReplyView {
	values := r.g.showValues
	red := r.t.redact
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
		if values {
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
			p := r.t.passkeyView(*s.Passkey)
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
		if o.Hidden = x.Secret || x.FromResponse && !values; !o.Hidden {
			s := cut(red.String(x.Value), 500)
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
	red := r.t.redact
	out := &questionView{Step: q.Step, StepID: q.StepID, Variable: q.Var, Secret: q.Secret, Answer: "value", Label: red.String(q.Label)}
	if !r.g.showValues && q.SafeLabel != "" {
		out.Label = red.String(q.SafeLabel)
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
		if r.g.showValues && !q.SecretOptions {
			x.Label, x.Value = cut(red.String(o.Label), 500), cut(red.String(o.Value), 500)
		}
		out.Options = append(out.Options, x)
	}
	return out
}

type passkeyView struct {
	ID       int64  `json:"id"`
	RPID     string `json:"rp_id"`
	User     string `json:"user"`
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
		if usable(p) && (args.RPID == "" || p.RPID == args.RPID) && strings.Contains(strings.ToLower(p.UserName), strings.ToLower(args.User)) {
			out = append(out, t.passkeyView(toFlowPasskey(p)))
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
	calls, _ := f.calls()
	for _, c := range calls {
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
		all, err := t.readFlows(ctx)
		if err != nil {
			return nil, err
		}
		out := []listedFlow{}
		for _, f := range all {
			if (args.Type == "" || args.Type == f.kind) && (args.ID == 0 || args.ID == f.id) {
				out = append(out, f.listed())
			}
		}
		return t.redacted(map[string]any{"flows": out})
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
		d.Generated = append(d.Generated, map[string]string{"variable": g.Var, "value": g.Value})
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

// redacted returns v as JSON with known secrets replaced.
func (t *tools) redacted(v any) (any, error) {
	b, err := marshal(v)
	if err != nil {
		return nil, err
	}
	return t.redact.JSON(b), nil
}

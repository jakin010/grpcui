package flows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jhump/protoreflect/desc"

	"github.com/fullstorydev/grpcui/internal/reqvars"
)

// maxStepRuns is how many steps a run can have, so that branches that go back
// can't run forever.
const maxStepRuns = 100

// Call is an RPC of a flow.
type Call struct {
	Service string `json:"service"`
	Method  string `json:"method"`
	Request struct {
		Data        json.RawMessage `json:"data"`
		Metadata    []Header        `json:"metadata"`
		TimeoutSecs float64         `json:"timeout_secs"`
	} `json:"request"`
}

// FullName returns the call's method as "pkg.Service/Method".
func (c Call) FullName() string { return c.Service + "/" + c.Method }

// Data returns the request message, before variables are filled in.
func (c Call) Data() json.RawMessage { return c.data() }

func (c Call) data() json.RawMessage {
	if d := notNull(c.Request.Data); d != nil {
		return d
	}
	return json.RawMessage("{}")
}

// Header is a header of a request. It is sent unless Enabled is false.
type Header struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Enabled *bool  `json:"enabled,omitempty"`
}

// On reports whether the header is sent.
func (h Header) On() bool { return h.Enabled == nil || *h.Enabled }

// Flow is an RPC flow.
type Flow struct {
	Generate []Generate `json:"generate"`
	Steps    []Step     `json:"steps"`
}

// Generate is a value made up at the start of a run.
type Generate struct {
	Var    string `json:"var"`
	Value  string `json:"value"`
	SaveTo string `json:"saveTo"`
}

// Step is a step of an RPC flow.
type Step struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Name string `json:"name"`
	Call
	PasskeyFlowID   int64  `json:"passkeyFlowId"`
	PasskeyFlowName string `json:"passkeyFlow"`

	Var     string   `json:"var"`
	SaveTo  string   `json:"saveTo"`
	Label   string   `json:"label"`
	Secret  bool     `json:"secret"`
	Choices *Choices `json:"choices"`

	// Of an upload step, of which Call.Method is the HTTP method. File is the
	// id of the step that chooses the file.
	File        string   `json:"file"`
	URL         string   `json:"url"`
	Headers     []Header `json:"headers"`
	HeadersFrom string   `json:"headersFrom"`

	Extract  []Extract `json:"extract"`
	Branches []Branch  `json:"branches"`
	OnError  string    `json:"onError"`
}

// Choices is the list that an input step offers.
type Choices struct {
	From      string `json:"from"`
	Path      string `json:"path"`
	LabelPath string `json:"labelPath"`
	ValuePath string `json:"valuePath"`
}

// Extract saves a value of a result into a variable.
type Extract struct {
	Var    string `json:"var"`
	From   string `json:"from"`
	Path   string `json:"path"`
	SaveTo string `json:"saveTo"`
	Header string `json:"header"`
	Prefix string `json:"prefix"`
}

// Branch says where to go when a step has a certain result.
type Branch struct {
	When struct {
		Field string `json:"field"`
		Code  string `json:"code"`
		Error bool   `json:"error"`
	} `json:"when"`
	Then struct {
		Goto       string `json:"goto"`
		End        string `json:"end"`
		Label      string `json:"label"`
		DetailPath string `json:"detailPath"`
	} `json:"then"`
}

func (b *Branch) why() string {
	switch {
	case b.When.Error:
		return "it failed"
	case b.When.Code != "":
		return "status " + strings.ToUpper(b.When.Code)
	}
	return "“" + b.When.Field + "” came back"
}

// PasskeyFlow returns the passkey flow that a step runs, or nil.
func (st *Step) PasskeyFlow(all []*PasskeyFlow) *PasskeyFlow {
	for _, f := range all {
		if f.ID == st.PasskeyFlowID {
			return f
		}
	}
	for _, f := range all {
		if st.PasskeyFlowName != "" && f.Name == st.PasskeyFlowName {
			return f
		}
	}
	return nil
}

// Title returns the step's name, or a description if it has none.
func (st *Step) Title(all []*PasskeyFlow) string {
	switch {
	case st.Name != "":
		return st.Name
	case st.Type == "passkey":
		if f := st.PasskeyFlow(all); f != nil {
			return "Passkey · " + f.Name
		}
		return "Passkey · missing flow"
	case st.Type == "input":
		if st.Label != "" {
			return "Ask · " + st.Label
		}
		return "Ask · {{" + st.Var + "}}"
	case st.Type == "file":
		if st.Label != "" {
			return "Choose a file · " + st.Label
		}
		return "Choose a file"
	case st.Type == "upload":
		return "Upload the file"
	}
	return st.FullName()
}

// Error is why something failed.
type Error struct {
	// Text says all. It can have values of the response in it.
	Text string
	// Safe has none.
	Safe string
}

func (e *Error) Error() string { return e.Text }

func plain(format string, args ...any) Error {
	s := fmt.Sprintf(format, args...)
	return Error{s, s}
}

func notOnServer(c Call) Error { return plain("%s isn't on this server.", c.FullName()) }

func hostError(err error) Error {
	var e *Error
	if errors.As(err, &e) {
		return *e
	}
	return Error{err.Error(), "grpcui couldn't do this."}
}

// Reply is the outcome of an RPC.
type Reply struct {
	// Err is why there is no response message, and Code the name of the gRPC
	// status, such as "NOT_FOUND", if the server gave one.
	Err               *Error
	Code              string
	Message           json.RawMessage
	Headers, Trailers []Header
	Details           []json.RawMessage // of the error
	Missing           []string          // variables that aren't defined
	HistoryID         int64
}

// Passkey is a stored passkey.
type Passkey struct {
	ID           int64
	RPID         string
	UserName     string
	CredentialID string
	LastUsed     string
}

// Question is what a run needs to know to go on. It has either Options,
// Passkeys or File, or none of them, if any text will do.
type Question struct {
	Step   int // counted from 1
	StepID string
	Var    string
	Label  string
	Secret bool
	// SafeLabel is Label without the values of variables that came from
	// responses or the environment, or are secret.
	SafeLabel string
	// SharedLabel is Label without the values of variables of the assistant.
	SharedLabel string
	Options     []Option
	// OwnOptions says that the list is a variable of the assistant, and
	// MixedOptions that one is only a part of it.
	OwnOptions, MixedOptions bool
	// SecretOptions says that the list came from a secret variable.
	SecretOptions bool
	Passkeys      []Passkey
	// File says that it asks for a file, and Sums that File.Sums is needed.
	File, Sums bool
}

// Option is an item to choose.
type Option struct {
	Label string
	// Value is what is saved, if the flow says which part of the item that is.
	Value string
}

// Answer is the answer to a Question.
type Answer struct {
	Stop      bool
	Text      string
	Option    int // index in Options
	PasskeyID int64
	File      *File
}

// Variable is a variable that a run set.
type Variable struct {
	Name, Value string
	Secret      bool
	// FromResponse says that a server sent it.
	FromResponse bool
	SaveTo       string // "flow", "env" or "global"
	// Own is text of the assistant, and Mixed is made from some and more.
	Own, Mixed bool
}

// Host is what a run needs from grpcui.
type Host interface {
	// Vars returns the variables in effect, without those of the run.
	Vars(ctx context.Context) (reqvars.Vars, error)
	// Method returns nil if the server doesn't have the method.
	Method(service, method string) *desc.MethodDescriptor
	// Call calls an RPC with data as its message. run are the run's variables,
	// which win over the others.
	Call(ctx context.Context, c Call, data json.RawMessage, run reqvars.Vars, passkeyFlow string) Reply
	// Upload sends a file that Ask returned.
	Upload(ctx context.Context, f *File, up Upload) Reply
	// Ask returns when there is an answer.
	Ask(ctx context.Context, q Question) (Answer, error)
	// SetVariable is told of every variable of the run.
	SetVariable(ctx context.Context, v Variable) error
	// SetHeader makes later calls send a header.
	SetHeader(ctx context.Context, name, value string, v Variable) error
	// StepChanged is told of a step when it starts and ends.
	StepChanged(s StepRun)

	Passkeys(ctx context.Context, rpID string) ([]Passkey, error) // the most recently used one first
	CreatePasskey(ctx context.Context, options json.RawMessage, origin string) (Passkey, json.RawMessage, error)
	ConfirmPasskey(ctx context.Context, id int64) error
	DiscardPasskey(ctx context.Context, id int64) error
	Sign(ctx context.Context, options json.RawMessage, origin string, id int64) (Passkey, json.RawMessage, error)
}

// States of a step.
const (
	StepRunning  = "running"
	StepDone     = "done"
	StepBranched = "branched" // it failed, and a branch went on from there
	StepFailed   = "failed"
	StepStopped  = "stopped"
)

// StepRun is one run of a step.
type StepRun struct {
	Run        int // counted from 1; a step can run more than once
	Number     int // of the step, counted from 1
	ID         string
	Title      string
	Type       string
	State      string
	Part       string // of a passkey flow: "begin", "sign", "finish" or "save"
	Code       string
	Err        *Error
	KeptGoing  bool
	Cases      []string // oneof cases that came back
	Undefined  []string // variables
	Saved      []string // variables
	Branch     string   // why it went elsewhere
	NextStep   int      // that a branch goes to
	Violations []Violation
	Response   json.RawMessage
	Passkey    *Passkey
	HistoryIDs []int64
}

// How a run ended.
const (
	EndSuccess = "success"
	EndOutcome = "outcome"
	EndFail    = "fail"
	EndStopped = "stopped"
)

// End is how a run ended.
type End struct {
	// OwnDetail says that Detail has text of the assistant.
	OwnDetail   bool
	Kind        string
	Err         *Error // of EndFail and EndStopped
	Label       string // of EndOutcome
	Detail      string // of EndOutcome; a value of the response
	FailedSteps int    // that it kept going after
}

// Options are options of a run.
type Options struct {
	// PasskeyID is the passkey to sign in with, instead of asking.
	PasskeyID int64
}

type runner struct {
	host     Host
	passkeys []*PasskeyFlow
	opts     Options
	vars     map[string]Variable
	files    map[string]*File // by the id of the step that chose it
	step     *StepRun
	// addresses are variables that files are uploaded to, and queries those of
	// them that are part of a query.
	addresses, queries map[string]bool
}

// result is what came of a step.
type result struct {
	err               *Error
	code              string
	message           json.RawMessage
	headers, trailers []Header
	details           []json.RawMessage
	input             string
	secret            bool // message and input came from a secret variable
	own, mixed        bool // the same for Variable.Own and Mixed
	stopped           bool
	method            *desc.MethodDescriptor // that message is a response of
	begin             bool                   // message is the begin response
}

// Run runs an RPC flow until it ends or ctx does.
func Run(ctx context.Context, f *Flow, passkeyFlows []*PasskeyFlow, host Host, opts Options) End {
	r := &runner{host: host, passkeys: passkeyFlows, opts: opts, vars: map[string]Variable{}, files: map[string]*File{}}
	r.addresses, r.queries = addressVariables(f)
	return r.run(ctx, f)
}

// RunPasskey runs a single passkey flow.
func RunPasskey(ctx context.Context, f *PasskeyFlow, host Host, opts Options) End {
	r := &runner{host: host, opts: opts, vars: map[string]Variable{}}
	r.step = &StepRun{Run: 1, Number: 1, Title: f.Name, Type: "passkey", State: StepRunning}
	r.changed()
	res := r.runPasskey(ctx, f)
	r.finishStep(res)
	end := End{Kind: EndSuccess}
	r.step.State = StepDone
	if res.stopped {
		e := plain("The run was stopped.")
		r.step.State = StepStopped
		end = End{Kind: EndStopped, Err: &e}
	}
	if res.err != nil {
		r.step.State, r.step.Err = StepFailed, res.err
		end = End{Kind: EndFail, Err: res.err}
	}
	r.changed()
	return end
}

func (r *runner) changed() { r.host.StepChanged(*r.step) }

func (r *runner) sub(part string) {
	r.step.Part = part
	r.changed()
}

func (r *runner) runVars() reqvars.Vars {
	out := reqvars.Vars{}
	for name, v := range r.vars {
		out[name] = reqvars.Var{Value: v.Value, Secret: v.Secret, Own: v.Own || v.Mixed}
	}
	return out
}

func (r *runner) allVars(ctx context.Context) (reqvars.Vars, error) {
	vars, err := r.host.Vars(ctx)
	if err != nil {
		return nil, err
	}
	out := reqvars.Vars{}
	for name, v := range vars {
		out[name] = v
	}
	for name, v := range r.runVars() {
		out[name] = v
	}
	return out, nil
}

// safeVars is vars with all marked as secret, but for those that the run made
// up or was told.
func (r *runner) safeVars(vars reqvars.Vars) reqvars.Vars {
	out := reqvars.Vars{}
	for name, v := range vars {
		own, ok := r.vars[name]
		v.Secret = v.Secret || !ok || own.FromResponse || v.Own
		out[name] = v
	}
	return out
}

// usesOwn reports whether one of the variables is the assistant's.
func usesOwn(vars reqvars.Vars, used []string) bool {
	return slices.ContainsFunc(used, func(n string) bool { return vars[n].Own })
}

func (r *runner) call(ctx context.Context, c Call, data json.RawMessage, passkeyFlow string) result {
	md := r.host.Method(c.Service, c.Method)
	if md == nil {
		e := notOnServer(c)
		return result{err: &e}
	}
	rep := r.host.Call(ctx, c, data, r.runVars(), passkeyFlow)
	for _, n := range rep.Missing {
		if !slices.Contains(r.step.Undefined, n) {
			r.step.Undefined = append(r.step.Undefined, n)
		}
	}
	if rep.HistoryID != 0 {
		r.step.HistoryIDs = append(r.step.HistoryIDs, rep.HistoryID)
	}
	return result{err: rep.Err, code: rep.Code, message: rep.Message, headers: rep.Headers, trailers: rep.Trailers, details: rep.Details, method: md}
}

func (r *runner) save(ctx context.Context, v Variable) error {
	v.Secret = v.Secret || reqvars.Sensitive(v.Name) || r.queries[v.Name] || r.addresses[v.Name] && signed(v.Value)
	if v.SaveTo == "" {
		v.SaveTo = "flow"
	}
	r.vars[v.Name] = v
	return r.host.SetVariable(ctx, v)
}

func names(list []string) string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = "{{" + n + "}}"
	}
	return strings.Join(out, ", ")
}

func failed(e Error) End { return End{Kind: EndFail, Err: &e} }

func (r *runner) generate(ctx context.Context, list []Generate) *Error {
	for _, g := range list {
		vars, err := r.allVars(ctx)
		if err != nil {
			e := hostError(err)
			return &e
		}
		t := vars.Text(g.Value)
		if len(t.Missing) > 0 {
			verb := "isn't"
			if len(t.Missing) > 1 {
				verb = "aren't"
			}
			e := plain("Generated value {{%s}} uses %s, which %s defined.", g.Var, names(t.Missing), verb)
			return &e
		}
		// one made from a variable of the environment is as hidden as that
		fromEnv := len(r.safeVars(vars).Text(g.Value).Secrets) > 0
		if err := r.save(ctx, Variable{Name: g.Var, Value: t.Sent, SaveTo: g.SaveTo, Secret: len(t.Secrets) > 0, FromResponse: fromEnv, Mixed: usesOwn(vars, t.Used)}); err != nil {
			e := hostError(err)
			return &e
		}
	}
	return nil
}

func (r *runner) run(ctx context.Context, f *Flow) End {
	if len(f.Steps) == 0 {
		return failed(plain("The flow has no steps yet."))
	}
	if e := r.generate(ctx, f.Generate); e != nil {
		return failed(*e)
	}
	continued := 0
	at := 0
	for runs := 1; at < len(f.Steps); runs++ {
		if ctx.Err() != nil {
			e := plain("The run was stopped.")
			return End{Kind: EndStopped, Err: &e}
		}
		if runs > maxStepRuns {
			return failed(plain("The flow ran %d steps without finishing. Check its branches for a loop.", maxStepRuns))
		}
		st := &f.Steps[at]
		r.step = &StepRun{Run: runs, Number: at + 1, ID: st.ID, Title: st.Title(r.passkeys), Type: st.Type, State: StepRunning}
		r.changed()
		next, end, kept := r.runStep(ctx, f, at)
		r.changed()
		if kept {
			continued++
		}
		if end != nil {
			end.FailedSteps = continued
			return *end
		}
		at = next
	}
	return End{Kind: EndSuccess, FailedSteps: continued}
}

// finishStep notes what a step's result says.
func (r *runner) finishStep(res result) {
	s := r.step
	s.Code = res.code
	s.Response = res.message
	if res.message != nil {
		if res.method != nil {
			s.Cases = oneofCases(res.method.GetOutputType(), res.message)
		}
		if !res.secret {
			s.Violations = violations(res.message, false)
		}
	} else if len(res.details) > 0 {
		s.Violations = violations(encode(res.details), true)
	}
}

// runStep runs a step and says which one is next. kept says that it failed
// but the flow keeps going.
func (r *runner) runStep(ctx context.Context, f *Flow, at int) (next int, end *End, kept bool) {
	st, s := &f.Steps[at], r.step
	n := at + 1
	var res result
	switch st.Type {
	case "input":
		res = r.ask(ctx, st)
	case "file":
		res = r.chooseFile(ctx, st)
	case "upload":
		res = r.upload(ctx, f, st)
	case "passkey":
		if pf := st.PasskeyFlow(r.passkeys); pf != nil {
			res = r.runPasskey(ctx, pf)
		} else {
			e := plain("The passkey flow this step runs no longer exists. Edit the flow to choose another.")
			res = result{err: &e}
		}
	default:
		res = r.call(ctx, st.Call, st.data(), "")
	}
	if ctx.Err() != nil {
		s.State = StepStopped
		e := plain("The run was stopped.")
		return 0, &End{Kind: EndStopped, Err: &e}, false
	}
	if res.stopped {
		s.State = StepStopped
		e := plain("Stopped at step %d.", n)
		return 0, &End{Kind: EndStopped, Err: &e}, false
	}
	if st.Type == "input" && res.err == nil {
		if err := r.save(ctx, Variable{Name: st.Var, Value: res.input, Secret: st.Secret || res.secret, SaveTo: st.SaveTo,
			FromResponse: st.Choices != nil, Own: res.own, Mixed: res.mixed}); err != nil {
			e := hostError(err)
			e.Text, e.Safe = "Couldn't save {{"+st.Var+"}}: "+e.Text, "Couldn't save {{"+st.Var+"}}: "+e.Safe
			res.err = &e
		} else {
			s.Saved = append(s.Saved, st.Var)
		}
	}
	r.finishStep(res)

	branch := matchBranch(st, res)
	var problems, safe []string
	if res.err == nil {
		for _, ex := range st.Extract {
			val := extract(ex, res)
			if val == nil {
				// not an error when a branch matched, or the value is in
				// another case of a oneof
				if branch == nil && (res.method == nil || !inOtherCase(res.method.GetOutputType(), res.message, ex)) {
					what := ex.Path
					switch {
					case ex.From == "header" || ex.From == "trailer":
						what = ex.From + " " + ex.Path
					case what == "":
						what = "the response"
					}
					p := "nothing at " + what + " for {{" + ex.Var + "}}"
					problems, safe = append(problems, p), append(safe, p)
				}
				continue
			}
			saveTo := ex.SaveTo
			if saveTo == "" {
				saveTo = "flow" // the header too
			}
			v := Variable{Name: ex.Var, Value: text(val), SaveTo: saveTo, Own: res.own, Mixed: res.mixed,
				Secret: st.Secret || res.secret || sensitivePath(ex) || reqvars.Sensitive(ex.Header)}
			v.Own = v.Own && (st.Type != "file" || ownPath(ex.Path))
			v.FromResponse = st.Type != "file" || !v.Own
			err := r.save(ctx, v)
			if err == nil && ex.Header != "" {
				err = r.host.SetHeader(ctx, strings.TrimSpace(ex.Header), ex.Prefix+"{{"+ex.Var+"}}", v)
			}
			if err != nil {
				e := hostError(err)
				problems = append(problems, "couldn't save {{"+ex.Var+"}}: "+e.Text)
				safe = append(safe, "couldn't save {{"+ex.Var+"}}: "+e.Safe)
				continue
			}
			if !slices.Contains(s.Saved, ex.Var) {
				s.Saved = append(s.Saved, ex.Var)
			}
		}
	}
	failure := res.err
	if failure == nil && len(problems) > 0 {
		failure = &Error{"Couldn't save variables: " + strings.Join(problems, "; "), "Couldn't save variables: " + strings.Join(safe, "; ")}
	}

	next = at + 1
	if branch != nil {
		s.Branch = branch.why()
		t := branch.Then
		switch {
		case t.Goto != "":
			j := slices.IndexFunc(f.Steps, func(x Step) bool { return x.ID == t.Goto })
			if j < 0 {
				e := failed(plain("Step %d goes to a step that no longer exists.", n))
				end = &e
				break
			}
			next, s.NextStep = j, j+1
		case t.End == "outcome":
			end = &End{Kind: EndOutcome, Label: t.Label}
			if t.Label == "" {
				end.Label = fmt.Sprintf("Ended at step %d", n)
			}
			// a part of a secret wouldn't be recognised as one
			if t.DetailPath != "" && res.message != nil && !res.secret {
				if d := get(res.message, t.DetailPath); d != nil {
					end.Detail, end.OwnDetail = text(d), res.own || res.mixed
				}
			}
		case t.End == "success":
			end = &End{Kind: EndSuccess}
		case t.End == "fail":
			e := plain("Step %d: %s", n, branch.why())
			if failure != nil {
				e = Error{fmt.Sprintf("Step %d: %s", n, failure.Text), fmt.Sprintf("Step %d: %s", n, failure.Safe)}
			} else if t.Label != "" {
				e = plain("Step %d: %s", n, t.Label)
			}
			x := failed(e)
			end = &x
		}
	}
	s.Err = failure
	switch {
	case failure != nil && (branch == nil || branch.Then.End == "fail"):
		s.State = StepFailed
		if end != nil {
			break
		}
		if st.OnError == "continue" && branch == nil {
			s.KeptGoing = true
			return next, nil, true
		}
		x := failed(Error{fmt.Sprintf("Step %d: %s", n, failure.Text), fmt.Sprintf("Step %d: %s", n, failure.Safe)})
		end = &x
	case failure != nil:
		s.State = StepBranched
	default:
		s.State = StepDone
	}
	return next, end, false
}

// sensitivePath reports whether the name of the field a value comes from
// suggests that it is a credential.
func sensitivePath(ex Extract) bool {
	return reqvars.Sensitive(ex.Path[strings.LastIndexByte(ex.Path, '.')+1:])
}

func extract(ex Extract, res result) json.RawMessage {
	path := strings.TrimSpace(ex.Path)
	if ex.From == "header" || ex.From == "trailer" {
		list := res.headers
		if ex.From == "trailer" {
			list = res.trailers
		}
		for _, h := range list {
			if strings.EqualFold(h.Name, path) {
				return quote(h.Value)
			}
		}
		return nil
	}
	if path == "" {
		return notNull(res.message)
	}
	return get(res.message, path)
}

// ExtractValue returns the value that ex takes from a reply, or false.
func ExtractValue(ex Extract, rep Reply) (string, bool) {
	v := extract(ex, result{message: rep.Message, headers: rep.Headers, trailers: rep.Trailers})
	if v == nil {
		return "", false
	}
	return text(v), true
}

func matchBranch(st *Step, res result) *Branch {
	for i := range st.Branches {
		b := &st.Branches[i]
		switch {
		case b.When.Error:
			if res.err != nil {
				return b
			}
		case b.When.Code != "":
			if res.err != nil && res.code != "" && res.code == strings.ToUpper(strings.TrimSpace(b.When.Code)) {
				return b
			}
		case b.When.Field != "":
			if res.message != nil && get(res.message, strings.TrimSpace(b.When.Field)) != nil {
				return b
			}
		}
	}
	return nil
}

// label fills in the label of a question, or uses other if it has none.
func (r *runner) label(q *Question, label, other string, vars reqvars.Vars) {
	q.Label, q.SafeLabel, q.SharedLabel = other, other, other
	if label == "" {
		return
	}
	shared := reqvars.Vars{}
	for n, v := range vars {
		v.Secret = v.Secret || v.Own
		shared[n] = v
	}
	q.Label = vars.Text(label).Shown
	q.SafeLabel = r.safeVars(vars).Text(label).Shown
	q.SharedLabel = shared.Text(label).Shown
}

func (r *runner) ask(ctx context.Context, st *Step) result {
	fail := func(e Error) result { return result{err: &e} }
	vars, err := r.allVars(ctx)
	if err != nil {
		return fail(hostError(err))
	}
	q := Question{Step: r.step.Number, StepID: st.ID, Var: st.Var, Secret: st.Secret}
	r.label(&q, st.Label, "Value for {{"+st.Var+"}}", vars)
	var items []json.RawMessage
	if c := st.Choices; c != nil {
		var e *Error
		var used []string
		if items, used, q.SecretOptions, e = choices(c, vars); e != nil {
			return fail(*e)
		}
		if usesOwn(vars, used) {
			q.OwnOptions = len(used) == 1 && isVariable(c.From) && !r.vars[used[0]].Mixed
			q.MixedOptions = !q.OwnOptions
		}
		if len(items) == 0 {
			return fail(plain("There is nothing to choose from: the list is empty."))
		}
		for _, it := range items {
			o := Option{Label: text(it)}
			if c.LabelPath != "" {
				if l := get(it, c.LabelPath); l != nil {
					o.Label = text(l)
				}
			}
			if c.ValuePath != "" && (isObject(it) || isList(it)) {
				if v := get(it, c.ValuePath); v != nil {
					o.Value = text(v)
				}
			}
			q.Options = append(q.Options, o)
		}
	}
	ans, err := r.host.Ask(ctx, q)
	if err != nil {
		return fail(hostError(err))
	}
	if ans.Stop {
		return result{stopped: true}
	}
	if items == nil {
		return result{input: ans.Text, message: encode(map[string]string{"value": ans.Text}), own: true}
	}
	if ans.Option < 0 || ans.Option >= len(items) {
		return fail(plain("There is no option %d.", ans.Option+1))
	}
	it := items[ans.Option]
	v := notNull(it)
	if st.Choices.ValuePath != "" {
		v = get(it, st.Choices.ValuePath)
	}
	res := result{message: it, secret: q.SecretOptions, own: q.OwnOptions, mixed: q.MixedOptions}
	if v != nil {
		res.input = text(v)
	}
	if !isObject(it) && !isList(it) {
		res.message = encode(map[string]string{"value": res.input})
	}
	return res
}

// isVariable reports whether from is just one variable.
func isVariable(from string) bool {
	from = strings.TrimSpace(from)
	return !strings.Contains(from, "{{") || strings.HasPrefix(from, "{{") && strings.Index(from, "}}") == len(from)-2
}

func choices(c *Choices, vars reqvars.Vars) (items []json.RawMessage, used []string, secret bool, _ *Error) {
	from := asVariable(c.From)
	bad := func(e Error) ([]json.RawMessage, []string, bool, *Error) { return nil, nil, false, &e }
	res, err := vars.JSON(quote(from))
	if len(res.Missing) > 0 {
		return bad(plain("The list comes from %s, which isn't defined. Save it in an earlier step.", names(res.Missing)))
	}
	if err != nil {
		return bad(plain("The list to choose from can't be read."))
	}
	list := res.Sent
	if s, ok := asString(list); ok {
		if list = json.RawMessage(s); !json.Valid(list) {
			e := plain("The list to choose from isn't JSON.")
			if len(res.Secrets) == 0 && !usesOwn(vars, res.Used) {
				e.Text = "The list to choose from isn't JSON: " + s // the host cuts it, after hiding secrets
			}
			return bad(e)
		}
	}
	if c.Path != "" {
		list = get(list, c.Path)
	}
	if !isList(list) {
		return bad(plain("The value to choose from isn't a list."))
	}
	return elements(list), res.Used, len(res.Secrets) > 0, nil
}

package mcpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/fullstorydev/grpcurl"
	"github.com/jhump/protoreflect/desc"

	"github.com/fullstorydev/grpcui"
	"github.com/fullstorydev/grpcui/internal"
	"github.com/fullstorydev/grpcui/internal/reqvars"
	"github.com/fullstorydev/grpcui/standalone"
	"github.com/fullstorydev/grpcui/storage"
)

const (
	maxResponseBytes = 100_000

	defaultMessages = 20
	maxMessages     = 200

	defaultTime       = 30 * time.Second
	maxTime           = 120 * time.Second
	defaultStreamTime = 10 * time.Second
	maxStreamTime     = 60 * time.Second
)

// invokeArgs are the arguments of the invoke_method tool.
type invokeArgs struct {
	Method            string            `json:"method"`
	Messages          []json.RawMessage `json:"messages"`
	Headers           []grpcui.Header   `json:"headers"`
	RemoveHeaders     []string          `json:"remove_headers"`
	TimeoutSeconds    float64           `json:"timeout_seconds"`
	MaxMessages       int               `json:"max_messages"`
	ExpectEnvironment *string           `json:"expect_environment"`
	// Environment is one of the assistant's own, to use instead of the
	// selected one.
	Environment string    `json:"environment"`
	Save        []saveArg `json:"save"`
}

// saveArg is a value of the answer to save in a variable.
type saveArg struct {
	Variable string `json:"variable"`
	From     string `json:"from"` // "response", "header" or "trailer"
	Path     string `json:"path"`
	Secret   bool   `json:"secret"`
}

// preparedCall is a call that only needs the user's permission. It never
// changes: the user is shown what is in it, and that is what is sent, even if
// variables, headers, the environment or the schema change meanwhile.
type preparedCall struct {
	client          string
	environmentID   int64
	environment     string // "" for none
	service, method string
	md              *desc.MethodDescriptor
	inv             *grpcui.Invocation

	template   []json.RawMessage // as the assistant wrote them
	shown      []json.RawMessage // filled in, except for secrets
	headers    []callHeader
	ownHeaders []grpcui.Header // the ones the assistant wrote, as written
	removed    []string        // headers it removed

	uses       []string            // sorted
	hide       []func()            // make the redactor know the headers' values
	permission *storage.Permission // for this method and environment, or nil
	limits     grpcui.InvocationLimits
	limitsNote string

	save []saveArg
	// flow is the name of the flow that makes the call, if one does.
	flow string
	// uploads says that the flow uploads files, so that addresses in answers
	// can be credentials in ways the redactor doesn't know.
	uploads bool
	// missing are variables that aren't defined. Only calls of flows are sent
	// with some.
	missing []string
	// variables are those of the assistant's environment that are secret, so
	// that the user can see what the assistant hides behind them.
	variables []variableView
}

// variableView is a variable of the assistant's environment, for the user.
type variableView struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
}

// callHeader is a header that is sent, for the user to see.
type callHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	// From is a scope, "assistant" or "command line".
	From string `json:"from"`
	// Hidden headers have no Value here.
	Hidden bool `json:"hidden,omitempty"`
}

// maxUses is how many places the user can be expected to look at.
const maxUses = 100

const (
	fromAssistant   = "assistant"
	fromCommandLine = "command line"
	fromFlow        = "flow"
	fromEnvironment = "environment"
)

func (c *preparedCall) fullName() string { return c.service + "/" + c.method }

// newUses returns those that the permission, if there is one, doesn't have.
func (c *preparedCall) newUses() []string {
	out := []string{}
	for _, u := range c.uses {
		if c.permission == nil || !slices.Contains(c.permission.Uses, u) {
			out = append(out, u)
		}
	}
	return out
}

// covered reports whether the user already allowed calls like this one.
func (c *preparedCall) covered() bool {
	return c.permission != nil && len(c.newUses()) == 0
}

func (c *preparedCall) showsValues() bool { return c.permission != nil && c.permission.ShowValues }

func (c *preparedCall) rule() (storage.Permission, bool) {
	return storage.Permission{EnvironmentID: c.environmentID, Environment: c.environment,
		Service: c.service, Method: c.method, Uses: c.uses}, true
}

func (c *preparedCall) coveredBy(perm storage.Permission) bool {
	with := *c
	with.permission = &perm
	return with.covered()
}

// preparer turns arguments into calls.
type preparer struct {
	host   standalone.MCPHost
	opts   Options
	store  reader
	redact *redactor
}

func newPreparer(host standalone.MCPHost, opts Options, store reader, r *redactor) *preparer {
	if opts.BearerToken != "" {
		r.addSecret(opts.BearerToken, hiddenLabel)
	}
	for _, h := range slices.Concat(host.InvokeOptions.ExtraMetadata, host.DefaultMetadata, opts.SecretHeaders) {
		name, value := reqvars.ParseHeader(h)
		addSensitiveHeader(r, name, value)
	}
	return &preparer{host: host, opts: opts, store: store, redact: r}
}

// addSensitiveHeader makes r hide the value of a header if its name suggests
// that it is a credential. Values with variables are left alone: those hide
// themselves.
func addSensitiveHeader(r *redactor, name, value string) {
	if !sensitive(name) || len(reqvars.Names(value)) > 0 {
		return
	}
	label := "[hidden: " + strings.ToLower(strings.TrimSpace(name)) + "]"
	r.addSecret(value, label)
	scheme, rest := authScheme(name, value)
	r.addSecret(rest, label)
	if scheme == "basic" {
		if b, err := base64.StdEncoding.DecodeString(rest); err == nil {
			if _, password, ok := strings.Cut(string(b), ":"); ok {
				r.addSecret(password, label)
			}
		}
	}
}

// authScheme splits the value of a header such as "Bearer abc". In the
// headers made for that, the first word is always the scheme.
func authScheme(name, value string) (scheme, rest string) {
	value = strings.TrimSpace(value)
	name = strings.ToLower(strings.TrimSpace(name))
	if s, rest, ok := strings.Cut(value, " "); ok {
		s = strings.ToLower(s)
		if s == "bearer" || s == "basic" || name == "authorization" || name == "proxy-authorization" {
			return s, strings.TrimSpace(rest)
		}
	}
	return "", value
}

// snapshot is a consistent view of the user's settings.
type snapshot struct {
	*storage.CallContext
	secret map[string]bool // names of variables in effect that are secret
	// usersSecret are those of the user, in any environment.
	usersSecret map[string]bool
	scopes      map[string][]reqvars.Row
	// defaults are the headers of -default-header.
	defaults []reqvars.Row
	// own are the headers of the assistant's environment and of the flow run.
	own []reqvars.Row
	run reqvars.Vars // of the flow run
	// headers are all of the user, also of the command line.
	headers []reqvars.Row
}

// chain returns the headers that a method inherits; see reqvars.Chain.
func (s *snapshot) chain(service, method string) []reqvars.Layer {
	layers := reqvars.Chain(s.defaults, s.scopes, service, method)
	i := 1 + slices.IndexFunc(layers, func(l reqvars.Layer) bool { return l.Source == "global" })
	return slices.Insert(layers, i, reqvars.Layer{Source: fromEnvironment, Rows: s.own})
}

func (s *snapshot) environment() (id int64, name string) {
	if s.Environment == nil {
		return 0, ""
	}
	return s.Environment.ID, s.Environment.Name
}

func (s *snapshot) environmentLabel() string {
	if _, name := s.environment(); name != "" {
		return fmt.Sprintf("%q", name)
	}
	return "no environment"
}

// snapshot reads the user's settings and makes the redactor know every
// secret in them. Every tool that returns data calls it first.
func (p *preparer) snapshot(ctx context.Context) (*snapshot, error) {
	cc, err := p.store.CallContext(ctx, p.host.ServerID)
	if err != nil {
		return nil, err
	}
	return p.newSnapshot(cc), nil
}

// snapshotIn is snapshot with the given environment (0 for none) instead of
// the selected one.
func (p *preparer) snapshotIn(ctx context.Context, environmentID int64) (*snapshot, error) {
	cc, err := p.store.CallContextIn(ctx, p.host.ServerID, environmentID)
	if err != nil {
		return nil, err
	}
	return p.newSnapshot(cc), nil
}

func (p *preparer) newSnapshot(cc *storage.CallContext) *snapshot {
	s := &snapshot{CallContext: cc, secret: map[string]bool{}, scopes: map[string][]reqvars.Row{}}
	inHeader := func(name, value string) {
		if sensitive(name) {
			for _, n := range reqvars.Names(value) {
				s.secret[n] = true
			}
		}
	}
	for _, h := range p.host.DefaultMetadata {
		name, value := reqvars.ParseHeader(h)
		s.defaults = append(s.defaults, reqvars.Row{Name: name, Value: value, Enabled: true})
		inHeader(name, value)
	}
	s.headers = slices.Clone(s.defaults)
	for _, h := range slices.Concat(p.host.InvokeOptions.ExtraMetadata, p.opts.SecretHeaders) {
		name, value := reqvars.ParseHeader(h)
		s.headers = append(s.headers, reqvars.Row{Name: name, Value: value})
	}
	for key, rows := range cc.Scopes {
		for _, r := range rows {
			s.scopes[key] = append(s.scopes[key], reqvars.Row(r))
			s.headers = append(s.headers, reqvars.Row(r))
			inHeader(r.Name, r.Value)
		}
	}
	userEnvs := append([]storage.Environment{cc.Globals}, cc.Environments...)
	userEnvs = slices.DeleteFunc(userEnvs, func(env storage.Environment) bool { return env.Source == storage.SourceAssistant })
	for _, env := range userEnvs {
		for _, v := range env.Vars {
			if v.Secret || sensitive(v.Name) {
				s.secret[v.Name] = true
			}
		}
	}
	s.usersSecret = maps.Clone(s.secret)

	// the first label of a value is kept, so start with the variables in use
	if cc.Environment != nil && cc.Environment.Source != storage.SourceAssistant {
		userEnvs = slices.Insert(userEnvs, 0, *cc.Environment)
	}
	for _, env := range userEnvs {
		for _, v := range env.Vars {
			if s.usersSecret[v.Name] {
				p.redact.addSecret(v.Value, "{{"+v.Name+"}}")
			}
		}
	}
	for _, rows := range s.scopes {
		for _, r := range rows {
			addSensitiveHeader(p.redact, r.Name, r.Value)
		}
	}

	// Those of the assistant come last, since addResponse needs the others. A
	// secret of its environments says nothing about variables of the user with
	// the same name.
	envs := cc.Environments
	if cc.Environment != nil {
		envs = append([]storage.Environment{*cc.Environment}, envs...)
	}
	for _, env := range envs {
		if env.Source != storage.SourceAssistant {
			continue
		}
		selected := cc.Environment != nil && env.ID == cc.Environment.ID
		inHeaders := map[string]bool{}
		for _, r := range env.Headers {
			for _, n := range reqvars.Names(r.Value) {
				inHeaders[n] = inHeaders[n] || sensitive(r.Name)
			}
		}
		for _, v := range env.Vars {
			if !v.Secret && !sensitive(v.Name) && !inHeaders[v.Name] && !s.usersSecret[v.Name] {
				continue
			}
			if selected && v.Enabled {
				s.secret[v.Name] = true
			}
			p.redact.addVariable(v.Value, "{{"+v.Name+"}}", v.Origin)
		}
	}
	if cc.Environment != nil {
		for _, r := range cc.Environment.Headers {
			s.own = append(s.own, reqvars.Row(r))
		}
	}
	return s
}

func (s *snapshot) vars() reqvars.Vars {
	named := func(env storage.Environment) []reqvars.NamedVar {
		var out []reqvars.NamedVar
		for _, v := range env.Vars {
			out = append(out, reqvars.NamedVar{Name: v.Name, Value: v.Value, Enabled: v.Enabled, Secret: s.secret[v.Name]})
		}
		return out
	}
	vars := reqvars.Merge(named(s.Globals))
	if s.Environment != nil {
		vars = reqvars.Merge(named(s.Globals), named(*s.Environment))
	}
	if s.Environment != nil && s.Environment.Source == storage.SourceAssistant {
		for _, e := range s.Environment.Vars {
			if v, ok := vars[e.Name]; ok && e.Enabled && e.Origin != "" {
				v.Own = true
				vars[e.Name] = v
			}
		}
	}
	maps.Copy(vars, s.run)
	return vars
}

// ownVars returns the variables that are in effect because they are in the
// environment in use, if that is one of the assistant.
func (s *snapshot) ownVars() map[string]variableView {
	out := map[string]variableView{}
	if s.Environment == nil || s.Environment.Source != storage.SourceAssistant {
		return out
	}
	for _, v := range s.Environment.Vars {
		if v.Enabled {
			out[v.Name] = variableView{v.Name, v.Value, s.secret[v.Name]}
		}
	}
	return out
}

// useFinder works out the uses of secrets and names that the user is asked
// about.
type useFinder struct {
	// vars are the ones in effect. Those of the assistant that carry a secret
	// of the user are secret here. Nothing else may show that, since the
	// assistant could use it to check guesses.
	vars    reqvars.Vars
	own     map[string]variableView
	carries map[string][]string // names of own variables -> secrets in them

	// settled are variables that the flow has certainly set before the call at
	// hand, so that those in own don't matter. generated ones have the uses of
	// the names in their values.
	settled   map[string]bool
	generated map[string][]string
}

func (s *snapshot) finder() *useFinder {
	f := &useFinder{vars: s.vars(), own: s.ownVars(), carries: map[string][]string{}, generated: map[string][]string{}}
	if len(f.own) == 0 {
		return f
	}
	users := map[string]*redactor{}
	for _, env := range append([]storage.Environment{s.Globals}, s.Environments...) {
		if env.Source == storage.SourceAssistant {
			continue
		}
		for _, v := range env.Vars {
			if s.usersSecret[v.Name] {
				if users[v.Name] == nil {
					users[v.Name] = newPlainRedactor()
				}
				users[v.Name].addSecret(v.Value, "\x00")
			}
		}
	}
	for _, h := range s.headers {
		key := "[" + reqvars.HeaderKey(h.Name) + "]" // no variable has such a name
		if users[key] == nil {
			users[key] = newPlainRedactor()
		}
		addSensitiveHeader(users[key], h.Name, h.Value)
	}
	for name, v := range f.own {
		texts := append(append([]string{v.Value}, jsonLeaves(v.Value)...), objectKeys([]byte(v.Value))...)
		for user, r := range users {
			if slices.ContainsFunc(texts, func(t string) bool { return r.String(t) != t }) {
				f.carries[name] = append(f.carries[name], user)
				vr := f.vars[name]
				vr.Secret = true
				f.vars[name] = vr
			}
		}
		slices.Sort(f.carries[name])
	}
	return f
}

// secret returns the uses of a secret variable in a place. A secret of the
// assistant is another use than one of the user with the same name: it can be
// removed without asking, and then the user's is sent.
func (f *useFinder) secret(name, place string) []string {
	v, isOwn := f.own[name]
	if !isOwn {
		return []string{"secret:" + name + "@" + place}
	}
	var uses []string
	if v.Secret {
		uses = append(uses, "own-secret:"+name+"@"+place)
	}
	for _, n := range f.carries[name] {
		uses = append(uses, "secret:"+n+"@"+place)
	}
	return uses
}

// names returns the uses of the assistant's variables in names of fields and
// headers. Their values are part of it: another one puts what is allowed in
// one place in another.
func (f *useFinder) names(texts ...string) []string {
	var uses []string
	for _, t := range texts {
		for _, n := range reqvars.Names(t) {
			if g, ok := f.generated[n]; ok {
				uses = append(uses, g...)
			} else if v, ok := f.own[n]; ok && !f.settled[n] {
				uses = append(uses, "own-name:"+n+"="+v.Value)
			}
		}
	}
	return uses
}

func splitMethod(md *desc.MethodDescriptor) (service, method string) {
	return md.GetService().GetFullyQualifiedName(), md.GetName()
}

// findMethod accepts "pkg.Service/Method" and "pkg.Service.Method".
func (p *preparer) findMethod(name string) (*desc.MethodDescriptor, error) {
	methods := p.host.Methods()
	if len(methods) == 0 {
		return nil, toolErrorf("no_schema", "grpcui hasn't loaded any methods yet. Try again later.")
	}
	want := strings.TrimPrefix(strings.TrimSpace(name), "/")
	for _, md := range methods {
		if s, m := splitMethod(md); want == s+"/"+m || want == s+"."+m {
			return md, nil
		}
	}
	msg := fmt.Sprintf("There is no method %s.", brief(name))
	if near := closest(want, methods); len(near) > 0 {
		msg += " Closest: " + strings.Join(near, ", ") + "."
	}
	return nil, &toolError{"unknown_method", msg + " Use list_methods."}
}

func closest(want string, methods []*desc.MethodDescriptor) []string {
	want = strings.ToLower(want)
	last := want[strings.LastIndexAny(want, "/.")+1:]
	type match struct {
		name string
		dist int
	}
	var all []match
	for _, md := range methods {
		s, m := splitMethod(md)
		if d := distance(last, strings.ToLower(m)); d <= max(2, len(m)/3) {
			all = append(all, match{s + "/" + m, 100*d + distance(want, strings.ToLower(s+"/"+m))})
		}
	}
	slices.SortStableFunc(all, func(a, b match) int { return a.dist - b.dist })
	var out []string
	for _, m := range all[:min(len(all), 3)] {
		out = append(out, m.name)
	}
	return out
}

// distance is the number of edits between two names.
func distance(a, b string) int {
	a, b = a[:min(len(a), 200)], b[:min(len(b), 200)]
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			d := diagonal
			if a[i] != b[j] {
				d = 1 + min(diagonal, row[j], row[j+1])
			}
			diagonal, row[j+1] = row[j+1], d
		}
	}
	return row[len(b)]
}

// checkServer returns an error if the server is known to be down.
func (p *preparer) checkServer() error {
	if state, reason := p.host.ServerState(); state == "down" {
		return toolErrorf("server_down", "The gRPC server %s can't be reached: %s. grpcui keeps checking; try again later.",
			p.host.Target, p.redact.String(strings.TrimSuffix(reason, ".")))
	}
	return nil
}

// prepare checks a call and works out everything about it. The user isn't
// asked about a call that can't be sent. The call is made in the selected
// environment, or in env if it isn't nil.
func (p *preparer) prepare(ctx context.Context, client string, args invokeArgs, env *storage.Environment) (*preparedCall, error) {
	if err := p.checkServer(); err != nil {
		return nil, err
	}
	md, err := p.findMethod(args.Method)
	if err != nil {
		return nil, err
	}
	var s *snapshot
	if env != nil {
		s, err = p.snapshotIn(ctx, env.ID)
	} else {
		s, err = p.snapshot(ctx)
	}
	if err != nil {
		return nil, err
	}
	call := &preparedCall{client: client, md: md, save: args.Save}
	_, call.environment = s.environment()
	if want := args.ExpectEnvironment; want != nil && *want != call.environment {
		wanted := "none"
		if *want != "" {
			wanted = brief(*want)
		}
		return nil, toolErrorf("environment_mismatch", "The user has %s selected, not %s. Nothing was sent.", s.environmentLabel(), wanted)
	}
	return call, p.build(s, call, args)
}

// build fills in a call that has its client and method descriptor.
func (p *preparer) build(s *snapshot, call *preparedCall, args invokeArgs) error {
	md := call.md
	call.ownHeaders = args.Headers
	call.service, call.method = splitMethod(md)
	call.environmentID, call.environment = s.environment()
	// headers that a flow sets are not known to the assistant, unlike its own
	ownSource := fromAssistant
	if call.flow != "" {
		ownSource = fromFlow
	}
	vars := s.vars()
	input := md.GetInputType().GetFullyQualifiedName()

	find := s.finder()
	ownVars := find.own
	showOwn := func(name string) {
		if v, ok := ownVars[name]; ok && v.Secret && !slices.Contains(call.variables, v) {
			call.variables = append(call.variables, v)
		}
	}

	var uses, missing []string
	known := map[string]bool{} // places the assistant knows of
	filledIn := false          // whether an error could show a variable's value
	secret := false            // whether a secret was filled in
	addMissing := func(names []string) { missing = append(missing, names...) }
	invalid := func(err error) error {
		if secret {
			return secretError{toolErrorf("invalid_request", "The request doesn't fit %s after filling in the variables. "+
				"The details are hidden because they could contain a variable's value.", input)}
		}
		if filledIn {
			return toolErrorf("invalid_request", "The request doesn't fit %s after filling in the variables. "+
				"The details are hidden because they could contain a variable's value.", input)
		}
		return toolErrorf("invalid_request", "The request doesn't fit %s: %v", input, err)
	}

	// messages
	var sent []json.RawMessage
	var badMessage error
	for _, raw := range args.Messages {
		res, err := vars.JSON(raw)
		filledIn = filledIn || len(res.Used) > 0
		secret = secret || len(res.Secrets) > 0
		addMissing(res.Missing)
		if err != nil {
			// it may be about a key that was filled in, but then there is
			// no telling, so check whether there are variables at all
			filledIn = filledIn || len(reqvars.Names(string(raw))) > 0 || !errors.Is(err, reqvars.ErrDuplicateKey)
			badMessage = err
			continue
		}
		if found, err := find.vars.JSON(raw); err == nil {
			for _, u := range found.Secrets {
				uses = append(uses, find.secret(u.Name, u.Place)...)
				showOwn(u.Name)
			}
		}
		uses = append(uses, find.names(objectKeys(raw)...)...)
		for _, u := range res.Secrets {
			known[u.Name+"@"+u.Place] = true
		}
		sent = append(sent, res.Sent)
		call.shown = append(call.shown, res.Shown)
		call.template = append(call.template, raw)
	}

	// headers
	skip := map[string]bool{}
	for _, name := range args.RemoveHeaders {
		skip[reqvars.HeaderKey(name)] = true
	}
	for _, h := range reqvars.Resolve(s.chain(call.service, call.method)) {
		if name := reqvars.HeaderKey(h.Name); skip[name] {
			skip[name] = false // once is enough
			call.removed = append(call.removed, name)
			uses = append(uses, "skip:"+name)
		}
	}
	own := make([]reqvars.Row, len(args.Headers))
	for i, h := range args.Headers {
		if reqvars.HeaderKey(h.Name) == "" {
			return toolErrorf("invalid_request", "A header has no name.")
		}
		own[i] = reqvars.Row{Name: h.Name, Value: h.Value, Enabled: true}
		if ownSource == fromAssistant {
			uses = append(uses, "header:"+reqvars.HeaderKey(h.Name))
		}
	}
	layers := append(s.chain(call.service, call.method),
		reqvars.Skip(call.removed), reqvars.Layer{Source: ownSource, Rows: own})
	// gRPC ignores these, so the user shouldn't see them as sent
	resolved := slices.DeleteFunc(reqvars.Resolve(layers), func(h reqvars.Header) bool {
		return h.Source != fromAssistant && grpcui.ReservedHeader(h.Name)
	})
	var sentHeaders []grpcui.Header
	var shownHeaders []callHeader
	for _, h := range resolved {
		name, value := vars.Text(h.Name), vars.Text(h.Value)
		addMissing(name.Missing)
		addMissing(value.Missing)
		if h.Source == fromAssistant {
			filledIn = filledIn || len(name.Used) > 0 || len(value.Used) > 0
			secret = secret || len(name.Secrets) > 0 || len(value.Secrets) > 0
			uses = append(uses, find.names(h.Name)...)
			for _, n := range find.vars.Text(h.Name).Secrets {
				uses = append(uses, find.secret(n, "header:{name}")...)
			}
			for _, n := range find.vars.Text(h.Value).Secrets {
				uses = append(uses, find.secret(n, "header:"+reqvars.HeaderKey(h.Name))...)
			}
		}
		for _, n := range slices.Concat(name.Secrets, value.Secrets) {
			showOwn(n)
		}
		if h.Source != fromAssistant && call.flow == "" {
			uses = append(uses, find.inherited(h, nil)...)
		}
		sentHeaders = append(sentHeaders, grpcui.Header{Name: name.Sent, Value: value.Sent})
		show := callHeader{Name: strings.ToLower(name.Shown), Value: value.Shown, From: h.Source}
		if h.Source != fromAssistant && len(value.Secrets) == 0 && (sensitive(name.Sent) || p.redact.String(value.Sent) != value.Sent) {
			show.Value, show.Hidden = "", true
		}
		shownHeaders = append(shownHeaders, show)
		if h.Source != fromAssistant || len(value.Secrets) > 0 {
			// the assistant knows the other values it wrote
			users := h.Source != fromAssistant && h.Source != fromEnvironment && h.Source != fromFlow &&
				!slices.ContainsFunc(reqvars.Names(h.Name+" "+h.Value), func(n string) bool {
					_, inRun := s.run[n]
					_, isOwn := ownVars[n]
					return inRun || isOwn
				})
			call.hide = append(call.hide, func() { p.hideHeader(name.Sent, h.Value, value.Sent, len(value.Secrets) > 0, users) })
		}
	}
	// Errors that don't depend on values come first.
	slices.Sort(missing)
	missing = slices.Compact(missing)
	if call.flow != "" {
		call.missing, missing = missing, nil
	}
	if len(missing) > 0 {
		more := len(missing) - 10
		missing = missing[:min(len(missing), 10)]
		for i, n := range missing {
			missing[i] = "{{" + n[:min(len(n), 200)] + "}}"
		}
		verb, where := "isn't", "Globals"
		if len(missing) > 1 {
			verb = "aren't"
		}
		if call.environment != "" {
			where = fmt.Sprintf("%q or Globals", call.environment)
		}
		names := strings.Join(missing, ", ")
		if more > 0 {
			names += fmt.Sprintf(" and %d more", more)
		}
		return toolErrorf("unknown_variable", "%s %s defined in %s. Use list_methods to see the variables, or ask the user to add what is missing.",
			names, verb, where)
	}
	slices.Sort(uses)
	call.uses = slices.Compact(uses)
	// The others are there because a variable of the assistant has a secret in
	// it. It must not learn that here.
	if n := len(known) + len(args.Headers) + len(call.removed); n > maxUses {
		return toolErrorf("invalid_request", "The request uses secrets and headers in %d places. At most %d are allowed.", n, maxUses)
	}
	var err error
	call.inv, err = grpcui.NewInvocation(md, sent, sentHeaders, p.host.InvokeOptions)
	if he := (*grpcui.HeaderError)(nil); errors.As(err, &he) {
		h := resolved[he.Index]
		if h.Source != fromAssistant {
			return toolErrorf("invalid_request", "The header %q (from %s) %s.", p.redact.String(h.Name), h.Source, he.Problem)
		}
		e := toolErrorf("invalid_request", "The header %s %s.", brief(h.Name), he.Problem)
		if len(vars.Text(h.Name).Secrets) > 0 || len(vars.Text(h.Value).Secrets) > 0 {
			return secretError{e}
		}
		return e
	} else if badMessage != nil {
		return invalid(badMessage)
	} else if err != nil {
		return invalid(err)
	}
	if call.headers, err = p.headersToShow(call.inv, sentHeaders, shownHeaders); err != nil {
		return err
	}

	for _, perm := range s.Permissions {
		if perm.Service == call.service && perm.Method == call.method {
			call.permission = &perm
		}
	}
	p.setLimits(call, args)
	return nil
}

// inherited returns the uses to ask about for a header that isn't in the
// request, but which the assistant can still change: one of its environment,
// or one of the user with a variable that its environment defines or that the
// flow sets.
func (f *useFinder) inherited(h reqvars.Header, setByFlow map[string]bool) []string {
	key := reqvars.HeaderKey(h.Name)
	isOwn := func(n string) bool { _, ok := f.own[n]; return ok || setByFlow[n] }
	uses := append(f.names(h.Name), "header:"+key)
	nameSecrets, valueSecrets := f.vars.Text(h.Name).Secrets, f.vars.Text(h.Value).Secrets
	if h.Source != fromEnvironment {
		if !slices.ContainsFunc(reqvars.Names(h.Name+" "+h.Value), isOwn) {
			return nil
		}
		// the user put their own secrets there, but not those in the
		// assistant's variables
		users := func(n string) bool { return len(f.carries[n]) == 0 }
		nameSecrets, valueSecrets = slices.DeleteFunc(nameSecrets, users), slices.DeleteFunc(valueSecrets, users)
	}
	for _, n := range nameSecrets {
		uses = append(uses, f.secret(n, "header:{name}")...)
	}
	for _, n := range valueSecrets {
		uses = append(uses, f.secret(n, "header:"+key)...)
	}
	return uses
}

// hideHeader makes the redactor know the whole value of a header that holds a
// secret, for when a part of it is written in the header itself, and for
// "-bin" headers, whose value is decoded before it is sent.
// users says that all of it is the user's.
func (p *preparer) hideHeader(name, template, sent string, hasSecret, users bool) {
	hide := p.redact.addResponse // with the user's secrets in it replaced
	if users {
		hide = p.redact.addSecret
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if !hasSecret && !sensitive(name) {
		return
	}
	label := "[hidden: " + name + "]"
	if strings.HasSuffix(name, "-bin") {
		for _, v := range grpcurl.MetadataFromHeaders([]string{name + ": " + sent})[name] {
			hide(v, label)
		}
	}
	if !sensitive(name) {
		return
	}
	addSensitiveHeader(p.redact, name, template)
	if _, rest := authScheme(name, template); !hasSecret || !isOneVariable(rest) {
		_, rest := authScheme(name, sent)
		hide(rest, label)
	}
}

func isOneVariable(s string) bool {
	return strings.HasPrefix(s, "{{") && strings.Index(s, "}}") == len(s)-2
}

// headersToShow describes the metadata that will be sent. It starts from the
// final metadata, so that nothing is sent without being listed.
func (p *preparer) headersToShow(inv *grpcui.Invocation, sent []grpcui.Header, shown []callHeader) ([]callHeader, error) {
	md := inv.Metadata()
	fromCLI := map[string]bool{}
	for _, h := range p.host.InvokeOptions.ExtraMetadata {
		name, _ := reqvars.ParseHeader(h)
		fromCLI[strings.ToLower(name)] = true
	}
	out := []callHeader{}
	count := map[string]int{}
	for i, h := range sent {
		if name := strings.ToLower(h.Name); !fromCLI[name] {
			out = append(out, shown[i])
			count[name]++
		}
	}
	names := make([]string, 0, len(md))
	for name := range md {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if fromCLI[name] {
			out = append(out, callHeader{Name: name, From: fromCommandLine, Hidden: true})
			count[name] = len(md[name])
		}
		if count[name] != len(md[name]) {
			internal.LogErrorf("the assistant's call has %d %q headers, but only %d are known", len(md[name]), name, count[name])
			return nil, errors.New("a header can't be shown to the user")
		}
	}
	return out, nil
}

func (p *preparer) setLimits(call *preparedCall, args invokeArgs) {
	def, most := defaultTime, maxTime
	if call.md.IsServerStreaming() {
		def, most = defaultStreamTime, maxStreamTime
	}
	if m := p.opts.MaxCallTime; m > 0 {
		def, most = min(def, m), min(most, m)
	}
	var notes []string
	call.limits = grpcui.InvocationLimits{Duration: def, Messages: defaultMessages, Bytes: maxResponseBytes}
	if t := args.TimeoutSeconds; t > most.Seconds() {
		call.limits.Duration = most
		notes = append(notes, fmt.Sprintf("timeout_seconds was lowered to %g.", most.Seconds()))
	} else if t > 0 {
		// 0 would mean no limit
		call.limits.Duration = max(time.Duration(t*float64(time.Second)), time.Millisecond)
	}
	if n := args.MaxMessages; n > maxMessages {
		call.limits.Messages = maxMessages
		notes = append(notes, fmt.Sprintf("max_messages was lowered to %d.", maxMessages))
	} else if n > 0 {
		call.limits.Messages = n
	}
	call.limitsNote = strings.Join(notes, " ")
}

// indent formats JSON for reading. It keeps the order of keys and the way
// numbers are written.
func indent(raw json.RawMessage) string {
	var b bytes.Buffer
	if err := json.Indent(&b, raw, "", "  "); err != nil {
		return string(raw)
	}
	return b.String()
}

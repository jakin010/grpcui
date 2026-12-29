package mcpserver

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fullstorydev/grpcui"
	"github.com/fullstorydev/grpcui/internal"
	"github.com/fullstorydev/grpcui/internal/flows"
	"github.com/fullstorydev/grpcui/internal/reqvars"
	"github.com/fullstorydev/grpcui/storage"
)

const maxName = 200

// environmentError turns errors about the assistant's environments into ones
// it is told about.
func environmentError(name string, err error) error {
	switch {
	case errors.Is(err, storage.ErrNotAssistants):
		return toolErrorf("not_your_environment", "The environment %s belongs to the user. Use another name, or leave it out to use the one that is selected.", brief(name))
	case errors.Is(err, storage.ErrEnvironmentSelected):
		return toolErrorf("environment_selected", "The user has the environment %s selected, so you can't change it now. Use another name, or ask them to select another one.", brief(name))
	case errors.Is(err, storage.ErrEnvironmentChanged), errors.Is(err, sql.ErrNoRows):
		return toolErrorf("unknown_environment", "You have no environment %s.", brief(name))
	case errors.Is(err, storage.ErrTooManyEnvironments):
		return toolErrorf("too_many_environments", "You have too many environments. Use one of your_environments in list_methods, or ask the user to delete some.")
	}
	return err
}

// ownEnvironment returns the assistant's environment with this name, made if
// needed. unused must be called at the end; it removes a new one that nothing
// was saved in. With change, it checks that the environment can be changed.
func (t *tools) ownEnvironment(ctx context.Context, name string, change bool) (*storage.Environment, func(), error) {
	if name = strings.TrimSpace(name); name == "" || len(name) > maxName {
		return nil, nil, toolErrorf("invalid_request", "The environment needs a name of at most %d bytes.", maxName)
	}
	t.inUse.mu.Lock()
	defer t.inUse.mu.Unlock()
	env, created, err := t.library.AssistantEnvironment(ctx, name, true)
	if err != nil {
		return nil, nil, environmentError(name, err)
	}
	if t.inUse.byID == nil {
		t.inUse.byID = map[int64]*environmentUsers{}
	}
	u := t.inUse.byID[env.ID]
	if u == nil {
		u = &environmentUsers{}
		t.inUse.byID[env.ID] = u
	}
	u.count++
	u.created = u.created || created
	unused := func() {
		if u.count--; u.count > 0 {
			return
		}
		delete(t.inUse.byID, env.ID)
		if u.created {
			if err := t.library.RemoveUnusedEnvironment(context.WithoutCancel(ctx), env.ID); err != nil {
				internal.LogErrorf("failed to remove an unused environment: %v", err)
			}
		}
	}
	if change {
		if err := t.library.CheckAssistantEnvironment(ctx, env.ID); err != nil {
			unused()
			return nil, nil, environmentError(name, err)
		}
	}
	return &env, func() {
		t.inUse.mu.Lock()
		defer t.inUse.mu.Unlock()
		unused()
	}, nil
}

// environmentUse counts the calls and runs that use each environment, so that
// a new one isn't removed while another call still needs it.
type environmentUse struct {
	mu   sync.Mutex
	byID map[int64]*environmentUsers
}

type environmentUsers struct {
	count   int
	created bool // by one of them
}

// snapshotFor returns the user's settings, or those with an environment of
// the assistant if name isn't empty.
func (t *tools) snapshotFor(ctx context.Context, name string) (*snapshot, error) {
	if name == "" {
		return t.prepare.snapshot(ctx)
	}
	env, _, err := t.library.AssistantEnvironment(ctx, strings.TrimSpace(name), false)
	if err != nil {
		return nil, environmentError(name, err)
	}
	s, err := t.prepare.snapshotIn(ctx, env.ID)
	return s, environmentError(name, err)
}

func checkVariable(name string) error {
	if name == "" || len(name) > maxName || strings.ContainsAny(name, "{} \t\r\n") || strings.HasPrefix(name, "$") {
		return toolErrorf("invalid_request", "%s isn't a name for a variable. Use one without spaces, braces or a $ in front.", brief(name))
	}
	return nil
}

func (s saveArg) from() string {
	if s.From == "" {
		return "response"
	}
	return s.From
}

// secretly reports whether to hide the value from the assistant.
func (s saveArg) secretly() bool {
	return s.Secret || sensitive(s.Variable) || sensitive(s.Path[strings.LastIndexByte(s.Path, '.')+1:])
}

func checkSave(args invokeArgs) error {
	if args.Environment != "" && args.ExpectEnvironment != nil {
		return toolErrorf("invalid_request", "Give environment or expect_environment, not both.")
	}
	if len(args.Save) > 0 && args.Environment == "" {
		return toolErrorf("invalid_request", "To save values, give environment: the name of an environment of your own. It is made if needed.")
	}
	var seen []string
	for _, s := range args.Save {
		if err := checkVariable(s.Variable); err != nil {
			return err
		}
		if slices.Contains(seen, s.Variable) {
			return toolErrorf("invalid_request", "%s is saved twice.", brief(s.Variable))
		}
		if s.from() != "response" && strings.TrimSpace(s.Path) == "" {
			return toolErrorf("invalid_request", "To save a %s, give its name as path.", s.from())
		}
		seen = append(seen, s.Variable)
	}
	return nil
}

// flowReply returns the result of a call as the flows package wants it.
func flowReply(res *grpcui.InvocationResult) flows.Reply {
	headers := func(list []grpcui.Header) []flows.Header {
		var out []flows.Header
		for _, h := range list {
			out = append(out, flows.Header{Name: h.Name, Value: h.Value})
		}
		return out
	}
	rep := flows.Reply{Headers: headers(res.Headers), Trailers: headers(res.Trailers), Details: res.Details}
	if len(res.Responses) > 0 {
		rep.Message = res.Responses[0]
	}
	return rep
}

// saveValues saves what the call asked for. It makes the redactor know the
// values that the assistant must not see: also those that the user didn't let
// it see in the answer.
func (t *tools) saveValues(ctx context.Context, call *preparedCall, res *grpcui.InvocationResult, showValues bool) (saved []savedValue, failed []notSaved) {
	ctx = context.WithoutCancel(ctx)
	rep := flowReply(res)
	for _, s := range call.save {
		if res.Code != 0 {
			failed = append(failed, notSaved{s.Variable, "The call failed."})
			continue
		}
		value, ok := flows.ExtractValue(flows.Extract{From: s.from(), Path: s.Path}, rep)
		if !ok {
			failed = append(failed, notSaved{s.Variable, "The answer has nothing there."})
			continue
		}
		secret, label := s.secretly() || !showValues, "{{"+s.Variable+"}}"
		if !showValues {
			t.redact.addAnswer(value, label)
		}
		if s.secretly() {
			t.redact.addSecret(value, label)
		}
		// a secret that the server sent back
		secret = secret || t.redact.library.String(value) != value
		if err := t.library.SetAssistantVariable(ctx, call.environmentID, s.Variable, value, secret); err != nil {
			e := t.toToolError("invoke_method", environmentError(call.environment, err))
			failed = append(failed, notSaved{s.Variable, e.Message})
			continue
		}
		saved = append(saved, savedValue{s.Variable, secret})
	}
	return saved, failed
}

type setVariableArgs struct {
	Environment string `json:"environment"`
	Name        string `json:"name"`
	Value       string `json:"value"`
	Secret      bool   `json:"secret"`
}

func (t *tools) setVariable(ctx context.Context, _ *mcp.CallToolRequest, args setVariableArgs) (any, error) {
	if t.approve.isPaused() {
		return nil, errPaused
	}
	if err := checkVariable(args.Name); err != nil {
		return nil, err
	}
	if len(args.Value) > maxResponseBytes {
		return nil, toolErrorf("invalid_request", "The value is too long. At most %d bytes are allowed.", maxResponseBytes)
	}
	env, unused, err := t.ownEnvironment(ctx, args.Environment, true)
	if err != nil {
		return nil, err
	}
	defer unused()
	secret := args.Secret || sensitive(args.Name)
	if err := t.library.SetAssistantVariable(ctx, env.ID, args.Name, args.Value, secret); err != nil {
		return nil, environmentError(env.Name, err)
	}
	return map[string]any{"environment": env.Name, "name": args.Name, "secret": secret}, nil
}

type removeVariableArgs struct {
	Environment string `json:"environment"`
	Name        string `json:"name"`
}

func (t *tools) removeVariable(ctx context.Context, _ *mcp.CallToolRequest, args removeVariableArgs) (any, error) {
	if t.approve.isPaused() {
		return nil, errPaused
	}
	name := strings.TrimSpace(args.Environment)
	env, _, err := t.library.AssistantEnvironment(ctx, name, false)
	if err != nil {
		return nil, environmentError(name, err)
	}
	// so that its value stays hidden
	if _, err := t.prepare.snapshot(ctx); err != nil {
		return nil, err
	}
	found, err := t.library.RemoveAssistantVariable(ctx, env.ID, args.Name, func(header string) bool {
		return slices.Contains(reqvars.Names(header), args.Name)
	})
	if err != nil {
		return nil, environmentError(name, err)
	}
	if !found {
		return nil, toolErrorf("unknown_variable", "Your environment %s has no variable %s.", brief(name), brief(args.Name))
	}
	return map[string]any{"environment": env.Name, "removed": args.Name}, nil
}

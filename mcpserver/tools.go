package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jhump/protoreflect/desc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fullstorydev/grpcui/internal"
	"github.com/fullstorydev/grpcui/internal/reqvars"
	"github.com/fullstorydev/grpcui/standalone"
	"github.com/fullstorydev/grpcui/storage"
)

const progressInterval = 10 * time.Second

// tools are the MCP tools. None of what they are given can grant permission.
type tools struct {
	host    standalone.MCPHost
	store   reader
	prepare *preparer
	library library
	approve interface {
		ask(ctx context.Context, req request) (grant, error)
		refuse(ctx context.Context, err error) error
		begin(ctx context.Context) (running context.Context, done func(), err error)
		follow() (running context.Context, done func(), err error)
		isPaused() bool
	}
	runs    *flowRuns
	inUse   environmentUse
	events  *events
	run     *runner
	answers interface {
		get(historyID int64) (answer, bool)
	}
	redact   *redactor
	requests *requests
	allowAll bool    // Options.AllowAll
	files    *folder // Options.FilesDir, or nil
}

func (a *approvals) isPaused() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.paused
}

func (t *tools) register(s *mcp.Server) {
	yes := true
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	addTool(t, s, &mcp.Tool{
		Name:        "list_methods",
		Description: "List the gRPC methods, the selected environment and the variables you can use.",
		Annotations: readOnly,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{
			"query":{"type":"string","description":"Only methods whose full name contains this, in any case."},
			"environment":{"type":"string","description":"Show the variables and access in this environment of your own."},
			"limit":{"type":"integer","minimum":1,"maximum":500,"description":"Default 100."},
			"offset":{"type":"integer","minimum":0}}}`),
	}, t.listMethods)
	addTool(t, s, &mcp.Tool{
		Name:        "describe_method",
		Description: "Describe a method: its request and response messages, with comments.",
		Annotations: readOnly,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["method"],"properties":{
			"method":{"type":"string","description":"Such as pkg.Service/Method."},
			"types":{"type":"array","items":{"type":"string"},"description":"Return only these message and enum types, by full name. For those in omitted_types."}}}`),
	}, t.describeMethod)
	addTool(t, s, &mcp.Tool{
		Name:        "invoke_method",
		Description: "Call a gRPC method. The user may have to allow it in grpcui first.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &yes},
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["method"],"properties":{
			"method":{"type":"string","description":"Such as pkg.Service/Method."},
			"messages":{"type":"array","items":{},"description":"The request as protobuf JSON. One message, or several if the method streams requests. A message is an object, except for well-known types like google.protobuf.StringValue, which is a string. {{name}} in strings and keys is replaced by the variable's value."},
			"headers":{"type":"array","description":"Headers to add to, or use instead of, those the user has set up.","items":{"type":"object","additionalProperties":false,"required":["name","value"],
				"properties":{"name":{"type":"string"},"value":{"type":"string"}}}},
			"remove_headers":{"type":"array","items":{"type":"string"},"description":"Names of headers the user has set up that shouldn't be sent."},
			"timeout_seconds":{"type":"number","exclusiveMinimum":0,"description":"Default 30, at most 120; for methods that stream responses 10 and 60."},
			"max_messages":{"type":"integer","minimum":1,"description":"Stop a stream after this many responses. Default 20, at most 200."},
			"expect_environment":{"type":"string","description":"Fail unless the user has this environment selected (\"\" for none). It doesn't select it."},
			"environment":{"type":"string","description":"Use an environment of your own instead of the selected one. It is made if needed. Only you save variables in it."},
			"save":{"type":"array","maxItems":20,"description":"Save values of a successful answer as variables in your environment, without having to see them. Needs environment.","items":{"type":"object","additionalProperties":false,"required":["variable"],"properties":{
				"variable":{"type":"string"},
				"from":{"type":"string","enum":["response","header","trailer"],"description":"Default response: the first message."},
				"path":{"type":"string","description":"Such as session.tokens[0].value, with proto field names, or the header's name. Empty for the whole message."},
				"secret":{"type":"boolean","description":"Hide the value from now on. Always so if the name suggests a credential."}}}}}}`),
	}, t.invokeMethod)
	addTool(t, s, &mcp.Tool{
		Name:        "read_history",
		Description: "Read recent calls: yours and the user's.",
		Annotations: readOnly,
		InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{
			"id":{"type":"integer","minimum":1,"description":"Only this entry, with its result if grpcui still has it."},
			"method":{"type":"string","description":"Only calls of this method."},
			"limit":{"type":"integer","minimum":1,"maximum":50,"description":"Default 20."}}}`),
	}, t.readHistory)
	t.registerFlowTools(s)
	t.registerLibraryTools(s)
}

// addTool adds a tool. This is the only way errors leave. Unexpected ones are
// only logged. Others may repeat what the assistant wrote, but it isn't
// redacted: that would tell which of its guesses are secrets.
func addTool[In any](t *tools, s *mcp.Server, tool *mcp.Tool, fn func(context.Context, *mcp.CallToolRequest, In) (any, error)) {
	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		ctx, done := t.requests.context(ctx, req)
		defer done()
		out, err := fn(ctx, req, in)
		var text json.RawMessage
		if err == nil {
			text, err = marshal(out)
		}
		if err != nil {
			e := t.toToolError(tool.Name, err)
			text, _ = marshal(map[string]any{"error": e})
		}
		return &mcp.CallToolResult{IsError: err != nil, Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}, nil, nil
	})
}

func (t *tools) toToolError(tool string, err error) *toolError {
	var e *toolError
	switch {
	case errors.As(err, &e):
		return e
	case errors.Is(err, errCancelled), errors.Is(err, context.Canceled):
		return &toolError{"cancelled", "The call was cancelled. Nothing was sent."}
	case errors.Is(err, errServerClosed):
		return &toolError{"cancelled", "grpcui is shutting down. Nothing was sent."}
	}
	internal.LogErrorf("MCP tool %s: %v", tool, err)
	return &toolError{"internal", "grpcui couldn't do this. See its log."}
}

func streaming(md *desc.MethodDescriptor) string {
	switch {
	case md.IsClientStreaming() && md.IsServerStreaming():
		return "bidi"
	case md.IsClientStreaming():
		return "client"
	case md.IsServerStreaming():
		return "server"
	}
	return "none"
}

type listArgs struct {
	Query       string `json:"query"`
	Environment string `json:"environment"`
	Limit       int    `json:"limit"`
	Offset      int    `json:"offset"`
}

type listedMethod struct {
	Method         string `json:"method"`
	Streaming      string `json:"streaming"`
	Access         string `json:"access"`
	ResponseValues bool   `json:"response_values"`
}

type listedVariable struct {
	Name   string `json:"name"`
	Secret bool   `json:"secret"`
}

func (t *tools) listMethods(ctx context.Context, _ *mcp.CallToolRequest, args listArgs) (any, error) {
	s, err := t.snapshotFor(ctx, args.Environment)
	if err != nil {
		return nil, err
	}
	state, _ := t.host.ServerState()
	out := struct {
		Target      string           `json:"target"`
		Server      string           `json:"server"`
		Environment *string          `json:"environment"`
		Own         []string         `json:"your_environments"`
		Methods     []listedMethod   `json:"methods"`
		Total       int              `json:"total"`
		Variables   []listedVariable `json:"variables"`
		Generated   []string         `json:"generated"`
	}{Target: t.host.Target, Server: state, Own: []string{}, Methods: []listedMethod{}, Variables: []listedVariable{}}
	for _, env := range s.Environments {
		if env.Source == storage.SourceAssistant {
			out.Own = append(out.Own, env.Name)
		}
	}
	for _, b := range reqvars.Builtins() {
		out.Generated = append(out.Generated, "{{"+b+"}}")
	}
	if s.Environment != nil {
		out.Environment = &s.Environment.Name
	}
	for name := range s.vars() {
		out.Variables = append(out.Variables, listedVariable{name, s.secret[name]})
	}
	slices.SortFunc(out.Variables, func(a, b listedVariable) int { return strings.Compare(a.Name, b.Name) })

	var found []listedMethod
	for _, md := range t.host.Methods() {
		service, method := splitMethod(md)
		m := listedMethod{Method: service + "/" + method, Streaming: streaming(md), Access: "ask"}
		if !strings.Contains(strings.ToLower(m.Method), strings.ToLower(args.Query)) {
			continue
		}
		for _, p := range s.Permissions {
			if p.Service == service && p.Method == method {
				m.Access, m.ResponseValues = "allowed", p.ShowValues
			}
		}
		if t.allowAll {
			m.Access, m.ResponseValues = "allowed", true
		}
		found = append(found, m)
	}
	slices.SortStableFunc(found, func(a, b listedMethod) int { return strings.Compare(a.Method, b.Method) })
	out.Total = len(found)
	limit := args.Limit
	if limit <= 0 {
		limit = 100
	}
	from := min(max(args.Offset, 0), len(found))
	out.Methods = append(out.Methods, found[from:min(from+min(limit, 500), len(found))]...)
	return out, nil
}

// sessionClient returns what a client calls itself.
func sessionClient(ss *mcp.ServerSession) string {
	if ss == nil {
		return ""
	}
	p := ss.InitializeParams()
	if p == nil || p.ClientInfo == nil {
		return ""
	}
	name := p.ClientInfo.Name
	name = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	return strings.TrimSpace(name)
}

func (t *tools) invokeMethod(ctx context.Context, req *mcp.CallToolRequest, args invokeArgs) (_ any, err error) {
	if t.approve.isPaused() {
		return nil, errPaused
	}
	if err := checkSave(args); err != nil {
		return nil, err
	}
	var env *storage.Environment
	if args.Environment != "" {
		var unused func()
		if env, unused, err = t.ownEnvironment(ctx, args.Environment, len(args.Save) > 0); err != nil {
			return nil, err
		}
		defer unused()
	}
	call, err := t.prepare.prepare(ctx, sessionClient(req.Session), args, env)
	if errors.As(err, new(secretError)) {
		return nil, t.approve.refuse(ctx, err)
	} else if err != nil {
		return nil, err
	}
	stop := reportProgress(ctx, req, says(waitingForUser))
	g, err := t.approve.ask(ctx, call)
	stop()
	if err != nil {
		return nil, err
	}
	running, done, err := t.approve.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	ans, res := t.run.run(running, call, g)
	if len(call.save) > 0 {
		ans.common.Saved, ans.common.NotSaved = t.saveValues(ctx, call, res, g.showValues)
		// it may hold what was just saved
		*ans = ans.redacted(t.redact)
	}
	return ans.reply(g.showValues), nil
}

const waitingForUser = "Waiting for the user to allow this in grpcui"

func says(what string) func() string { return func() string { return what } }

// reportProgress tells the client, if it wants to know, that the call is
// waiting, so that it doesn't give up.
func reportProgress(ctx context.Context, req *mcp.CallToolRequest, message func() string) (stop func()) {
	token := req.Params.GetProgressToken()
	if token == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(progressInterval)
		defer tick.Stop()
		for n := 1; ; n++ {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
					ProgressToken: token, Progress: float64(n), Message: message(),
				})
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

type historyArgs struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	Limit  int    `json:"limit"`
}

// historyEntry is what is used of the entries that historyItem and the web
// form make.
type historyEntry struct {
	ID         int64   `json:"id"`
	Source     string  `json:"source"`
	Service    string  `json:"service"`
	Method     string  `json:"method"`
	StartTime  string  `json:"startTime"`
	DurationMS float64 `json:"durationMS"`
	Request    struct {
		Metadata []struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Data json.RawMessage `json:"data"`
	} `json:"request"`
	Template      json.RawMessage `json:"template"`
	Server        *string         `json:"server"`
	EnvironmentID int64           `json:"environmentId"`
	Environment   string          `json:"environment"`
	Flow          string          `json:"flow"`
	FailureStatus string          `json:"failureStatus"`
	ResponseData  *struct {
		Error *replyStatus `json:"error"`
		Count int          `json:"responseMsgCount"`
	} `json:"responseData"`
}

type entryReply struct {
	ID            int64             `json:"id"`
	Method        string            `json:"method"`
	By            string            `json:"by"`
	Flow          string            `json:"flow,omitempty"`
	Time          string            `json:"time"`
	Environment   *string           `json:"environment"`
	Status        *replyStatus      `json:"status"`
	Failed        string            `json:"failed,omitempty"`
	DurationMS    float64           `json:"duration_ms"`
	ResponseCount int               `json:"response_count"`
	Request       []json.RawMessage `json:"request,omitempty"`
	RequestFields []string          `json:"request_fields,omitempty"`
	HeaderNames   []string          `json:"request_header_names"`
	ValuesHidden  bool              `json:"values_hidden"`
	Result        any               `json:"result,omitempty"`
}

func (t *tools) readHistory(ctx context.Context, _ *mcp.CallToolRequest, args historyArgs) (any, error) {
	if _, err := t.prepare.snapshot(ctx); err != nil { // for the redactor
		return nil, err
	}
	q := storage.HistoryQuery{ID: args.ID, Limit: 20}
	if args.Limit > 0 {
		q.Limit = min(args.Limit, 50)
	}
	if name := strings.TrimPrefix(strings.TrimSpace(args.Method), "/"); name != "" {
		i := strings.LastIndexAny(name, "/.")
		if i <= 0 || i == len(name)-1 {
			return nil, toolErrorf("unknown_method", "There is no method %s. Use list_methods.", brief(args.Method))
		}
		q.Service, q.Method = name[:i], name[i+1:]
	}
	items, err := t.store.History(ctx, t.host.Target, q)
	if err != nil {
		return nil, err
	}
	if args.ID != 0 && len(items) == 0 {
		return nil, toolErrorf("not_found", "There is no history entry %d.", args.ID)
	}
	perms, err := t.store.Permissions(ctx, t.host.ServerID)
	if err != nil {
		return nil, err
	}
	methods := map[string]*desc.MethodDescriptor{}
	for _, md := range t.host.Methods() {
		s, m := splitMethod(md)
		methods[s+"/"+m] = md
	}

	entries := []entryReply{}
	for _, item := range items {
		var h historyEntry
		if err := json.Unmarshal(item, &h); err != nil {
			// the web form can store anything
			internal.LogErrorf("MCP tool read_history: skipped an entry with an unexpected format")
			continue
		}
		// Only a permission for the environment and the server that the call
		// was made with counts. History is kept by address, so it can hold
		// calls to other servers.
		allowed := h.Server != nil && *h.Server == t.host.ServerID && slices.ContainsFunc(perms, func(p storage.Permission) bool {
			return p.ShowValues && p.Service == h.Service && p.Method == h.Method && p.EnvironmentID == h.EnvironmentID
		})
		entries = append(entries, t.describeEntry(h, methods[h.Service+"/"+h.Method], allowed, args.ID != 0))
	}
	return map[string]any{"entries": entries}, nil
}

func (t *tools) describeEntry(h historyEntry, md *desc.MethodDescriptor, allowed, withResult bool) entryReply {
	e := entryReply{
		ID: h.ID, Method: h.Service + "/" + h.Method, By: "user", Time: t.redact.String(h.StartTime),
		DurationMS: h.DurationMS, HeaderNames: []string{}, ValuesHidden: !allowed,
	}
	if h.Environment != "" {
		e.Environment = &h.Environment
	}
	e.Flow = t.redact.String(h.Flow)
	switch {
	case h.ResponseData == nil:
		e.Failed = t.redact.String(h.FailureStatus)
		if e.Failed == "" {
			e.Failed = "unknown"
		}
	case h.ResponseData.Error != nil:
		e.ResponseCount = h.ResponseData.Count
		e.Status = h.ResponseData.Error
		e.Status.Name = t.redact.String(e.Status.Name)
	default:
		e.ResponseCount = h.ResponseData.Count
		e.Status = &replyStatus{0, "OK"}
	}
	for _, m := range h.Request.Metadata {
		if n := t.redact.String(m.Name); n != "" && !slices.Contains(e.HeaderNames, n) {
			e.HeaderNames = append(e.HeaderNames, n)
		}
	}

	mine := h.Source == storage.SourceAssistant
	if mine {
		e.By = "assistant"
	}
	if h.Template != nil && mine && h.Flow == "" {
		// as the assistant wrote it; redacting it would confirm guesses
		e.Request = asMessages(md, h.Template)
	} else if h.Template != nil && allowed && (!mine || t.sharesRun(h.ID)) {
		// The variables in it are not filled in. In a run of a passkey flow it
		// has values of the answer before it, which can be hidden ones.
		e.Request = t.redact.messages(asMessages(md, h.Template))
	} else if md != nil {
		// entries without a template have values filled in, maybe old ones
		// that the redactor doesn't know
		data := h.Request.Data
		if h.Template != nil {
			data = h.Template
		}
		e.RequestFields = fieldPaths(md.GetInputType(), asMessages(md, data))
	}

	if mine {
		if a, ok := t.answers.get(h.ID); ok {
			// a run can pass on values of other methods, which it hides
			values := a.showValues || allowed && h.Flow == ""
			e.ValuesHidden = !values
			if withResult {
				a = a.redacted(t.redact)
				e.Result = a.reply(values)
			}
		}
	}
	return e
}

// sharesRun reports whether the assistant may see the values of the run that
// made a call. After a restart that isn't known.
func (t *tools) sharesRun(historyID int64) bool {
	a, ok := t.answers.get(historyID)
	return ok && a.showValues
}

// asMessages returns the messages of a history entry, which are in an array
// if the method streams requests. Without a method (nil), any array is taken
// for that, though it could also be a single google.protobuf.ListValue.
func asMessages(md *desc.MethodDescriptor, data json.RawMessage) []json.RawMessage {
	var list []json.RawMessage
	if (md == nil || md.IsClientStreaming()) && json.Unmarshal(data, &list) == nil {
		return list
	}
	if len(data) == 0 {
		return nil
	}
	return []json.RawMessage{data}
}

func (s *snapshot) describeInherited(p *preparer, md *desc.MethodDescriptor) []inheritedHeader {
	service, method := splitMethod(md)
	out := []inheritedHeader{}
	fromCLI := map[string]bool{}
	for _, h := range p.host.InvokeOptions.ExtraMetadata {
		name, _ := reqvars.ParseHeader(h)
		if name = strings.ToLower(name); !fromCLI[name] {
			fromCLI[name] = true
			out = append(out, inheritedHeader{Name: name, From: fromCommandLine, Variables: []string{}})
		}
	}
	for _, h := range reqvars.Resolve(s.chain(service, method)) {
		if fromCLI[strings.ToLower(h.Name)] {
			continue
		}
		vars := reqvars.Names(h.Value)
		if vars == nil {
			vars = []string{}
		}
		out = append(out, inheritedHeader{Name: p.redact.String(h.Name), From: h.Source, Variables: vars})
	}
	return out
}

type inheritedHeader struct {
	Name      string   `json:"name"`
	From      string   `json:"from"`
	Variables []string `json:"variables"`
}

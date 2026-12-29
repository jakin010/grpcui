package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/fullstorydev/grpcui"
	"github.com/fullstorydev/grpcui/internal"
	"github.com/fullstorydev/grpcui/standalone"
)

// maxAnswers is how many answers are kept in memory.
const maxAnswers = 50

// answer is the redacted result of a call.
type answer struct {
	historyID int64 // 0 if it couldn't be stored
	common    replyCommon
	values    replyValues
	hidden    replyHidden
	// showValues says that the assistant may see the values.
	showValues bool
}

type replyCommon struct {
	HistoryID     int64        `json:"history_id,omitempty"`
	Method        string       `json:"method"`
	Environment   *string      `json:"environment"`
	Status        any          `json:"status"`
	DurationMS    float64      `json:"duration_ms"`
	ResponseCount int          `json:"response_count"`
	Undecodable   int          `json:"undecodable_responses,omitempty"`
	CutOff        *cutOff      `json:"cut_off,omitempty"`
	LimitsNote    string       `json:"limits_note,omitempty"`
	InvalidFields []string     `json:"invalid_fields,omitempty"`
	Saved         []savedValue `json:"saved,omitempty"`
	NotSaved      []notSaved   `json:"not_saved,omitempty"`
	ValuesHidden  bool         `json:"values_hidden"`
}

type savedValue struct {
	Variable string `json:"variable"`
	Secret   bool   `json:"secret"`
}

type notSaved struct {
	Variable string `json:"variable"`
	Reason   string `json:"reason"`
}

type cutOff struct {
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type replyStatus struct {
	Code uint32 `json:"code"`
	Name string `json:"name"`
}

type replyFullStatus struct {
	replyStatus
	Message string            `json:"message,omitempty"`
	Details []json.RawMessage `json:"details,omitempty"`
}

type replyValues struct {
	status    replyFullStatus
	Responses []json.RawMessage `json:"responses"`
	Headers   []grpcui.Header   `json:"headers"`
	Trailers  []grpcui.Header   `json:"trailers"`
}

type replyHidden struct {
	ResponseFields []string `json:"response_fields"`
	HeaderNames    []string `json:"header_names"`
	TrailerNames   []string `json:"trailer_names"`
	Note           string   `json:"note"`
}

// reply is what the assistant gets, with or without values.
func (a *answer) reply(values bool) any {
	c := a.common
	c.HistoryID = a.historyID
	c.ValuesHidden = !values
	if values {
		c.Status = a.values.status
		return struct {
			replyCommon
			replyValues
		}{c, a.values}
	}
	c.Status = a.values.status.replyStatus
	h := a.hidden
	h.Note = "The user hasn't allowed you to see response values for this method in this environment. "
	if a.historyID != 0 {
		h.Note += fmt.Sprintf("They can share this answer from its entry in grpcui's history; then use read_history with id %d. ", a.historyID)
	}
	h.Note += "Don't repeat the call just to see the values."
	return struct {
		replyCommon
		replyHidden
	}{c, h}
}

// redacted returns the answer without secrets that became known after the
// call, such as a token that the user saved from it.
func (a answer) redacted(r *redactor) answer {
	a.values.status.Message = r.String(a.values.status.Message)
	a.values.status.Details = r.messages(a.values.status.Details)
	a.values.Responses = r.messages(a.values.Responses)
	a.values.Headers = r.headers(a.values.Headers)
	a.values.Trailers = r.headers(a.values.Trailers)
	return a
}

// answers keeps the last ones in memory. The database never gets them.
type answers struct {
	mu   sync.Mutex
	list []*answer // oldest first
}

func (as *answers) add(a *answer) {
	as.mu.Lock()
	defer as.mu.Unlock()
	as.list = append(as.list, a)
	if len(as.list) > maxAnswers {
		as.list = slices.Delete(as.list, 0, len(as.list)-maxAnswers)
	}
}

// get returns a copy.
func (as *answers) get(historyID int64) (answer, bool) {
	as.mu.Lock()
	defer as.mu.Unlock()
	for _, a := range as.list {
		if a.historyID == historyID {
			return *a, true
		}
	}
	return answer{}, false
}

// share lets the assistant see an answer, or not anymore.
func (as *answers) share(historyID int64, shared bool) bool {
	as.mu.Lock()
	defer as.mu.Unlock()
	for _, a := range as.list {
		if a.historyID == historyID {
			a.showValues = shared
			return true
		}
	}
	return false
}

// runner sends calls.
type runner struct {
	host    standalone.MCPHost
	redact  *redactor
	store   recorder
	answers *answers
}

// run sends the call and returns its answer, which is redacted. The result
// isn't: it is only for saving variables and for going on with a flow, and must
// not reach the assistant.
func (r *runner) run(ctx context.Context, call *preparedCall, g grant) (*answer, *grpcui.InvocationResult) {
	for _, hide := range call.hide {
		hide()
	}
	start := time.Now()
	res := call.inv.Run(ctx, r.host.Channel, call.limits)
	stopped := errors.Is(context.Cause(ctx), errPaused)

	ans := &answer{showValues: g.showValues}
	ans.common = replyCommon{
		Method:        call.fullName(),
		DurationMS:    float64(res.Duration.Microseconds()) / 1000,
		ResponseCount: res.Received,
		Undecodable:   res.Undecodable,
		CutOff:        describeCutOff(res, call, stopped),
		LimitsNote:    call.limitsNote,
		InvalidFields: invalidFields(call.md.GetInputType(), res.Details),
	}
	if call.environment != "" {
		ans.common.Environment = &call.environment
	}
	responses, headers, trailers := r.redact.messages(res.Responses), r.redact.headers(res.Headers), r.redact.headers(res.Trailers)
	message, details := r.redact.String(res.Message), r.redact.messages(res.Details)
	if call.uploads {
		message = hideAddresses(message)
		for _, list := range [][]json.RawMessage{responses, details} {
			for i := range list {
				list[i] = hideAddressesJSON(list[i])
			}
		}
		for _, list := range [][]grpcui.Header{headers, trailers} {
			for i := range list {
				list[i].Value = hideAddresses(list[i].Value)
			}
		}
	}
	ans.hidden = replyHidden{
		ResponseFields: fieldPaths(call.md.GetOutputType(), res.Responses),
		HeaderNames:    r.names(res.Headers),
		TrailerNames:   r.names(res.Trailers),
	}
	ans.values = replyValues{
		status: replyFullStatus{
			replyStatus: replyStatus{res.Code, res.Name},
			Message:     message,
			Details:     details,
		},
		Responses: responses,
		Headers:   headers,
		Trailers:  trailers,
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	id, err := r.store.AddAssistantCall(ctx, r.host.Target, historyItem(r.host, call, g, start, ans))
	if err != nil {
		internal.LogErrorf("failed to store the assistant's call in history: %v", err)
		return ans, res
	}
	ans.historyID = id
	kept := *ans // the caller's isn't shared with other goroutines
	r.answers.add(&kept)
	return ans, res
}

func (r *runner) names(headers []grpcui.Header) []string {
	out := []string{}
	for _, h := range headers {
		if n := r.redact.String(h.Name); !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func describeCutOff(res *grpcui.InvocationResult, call *preparedCall, stopped bool) *cutOff {
	still := ""
	if call.md.IsServerStreaming() {
		still = " The stream had not ended."
	}
	switch {
	case stopped && res.Code != uint32(codes.OK):
		return &cutOff{"paused", "The user paused the assistant, which stopped the call. The server may have handled it already."}
	case res.CutOff == grpcui.CutOffMessages:
		return &cutOff{res.CutOff, fmt.Sprintf("Stopped after %d messages.%s", call.limits.Messages, still)}
	case res.CutOff == grpcui.CutOffTime:
		return &cutOff{res.CutOff, fmt.Sprintf("Stopped after %g seconds.%s", call.limits.Duration.Seconds(), still)}
	case res.CutOff == grpcui.CutOffSize:
		return &cutOff{res.CutOff, "Stopped because the responses are larger than 100 KB. Ask for less, for example a smaller page."}
	}
	return nil
}

// historyItem has the format of the entries that the web form stores, and
// more. Its request holds no secrets, so that the form fills them in again.
func historyItem(host standalone.MCPHost, call *preparedCall, g grant, start time.Time, ans *answer) json.RawMessage {
	data := func(messages []json.RawMessage) any {
		out := []json.RawMessage{}
		for _, m := range messages {
			out = append(out, quoteLongs(call.md.GetInputType(), m))
		}
		switch {
		case call.md.IsClientStreaming():
			return out
		case len(out) == 0:
			return struct{}{}
		}
		return out[0]
	}
	sent := []callHeader{}
	for _, h := range call.headers {
		if h.From != fromCommandLine {
			if call.uploads {
				h.Value = hideAddresses(h.Value)
			}
			sent = append(sent, h)
		}
	}
	own := []grpcui.Header{}
	for _, h := range call.ownHeaders {
		own = append(own, grpcui.Header{Name: strings.TrimSpace(h.Name), Value: h.Value})
	}
	shown := slices.Clone(call.shown)
	if call.uploads {
		for i := range shown {
			shown[i] = hideAddressesJSON(shown[i])
		}
	}
	response := map[string]any{"responseMsgCount": ans.common.ResponseCount}
	if st := ans.values.status.replyStatus; st.Code != 0 {
		response["error"] = st
	}
	if ans.common.CutOff != nil {
		response["cutOff"] = ans.common.CutOff.Reason
	}
	item, err := marshal(map[string]any{
		"service":    call.service,
		"method":     call.method,
		"startTime":  start.UTC().Format("2006-01-02T15:04:05.000Z"),
		"durationMS": ans.common.DurationMS,
		"request": map[string]any{
			"timeout_seconds": call.limits.Duration.Seconds(),
			"metadata":        sent,
			"data":            data(shown),
		},
		"ownMetadata":   own,
		"template":      data(call.template),
		"server":        host.ServerID,
		"environmentId": call.environmentID,
		"environment":   call.environment,
		"client":        call.client,
		"flow":          call.flow,
		"approval":      g.how,
		"responseData":  response,
	})
	if err != nil {
		internal.LogErrorf("failed to describe the assistant's call: %v", err)
		return json.RawMessage(`{}`)
	}
	return item
}

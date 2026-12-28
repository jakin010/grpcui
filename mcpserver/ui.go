package mcpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/fullstorydev/grpcui/internal"
	"github.com/fullstorydev/grpcui/standalone"
	"github.com/fullstorydev/grpcui/storage"
)

// csrfHeader is checked by standalone.Handler. Its value is the same in all
// pages of a browser.
const csrfHeader = "X-Grpcui-Csrf-Token"

// ui serves the web form. Only it can allow calls.
type ui struct {
	host    standalone.MCPHost
	store   reader
	approve *approvals
	answers *answers
	events  *events
	clients func() []string // names of those that are connected
	// allowAll is Options.AllowAll.
	allowAll bool
	mux      http.ServeMux
}

func newUI(host standalone.MCPHost, store reader, a *approvals, ans *answers, ev *events, clients func() []string, allowAll bool) http.Handler {
	u := &ui{host: host, store: store, approve: a, answers: ans, events: ev, clients: clients, allowAll: allowAll}
	u.mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		ev.serve(w, r, r.Header.Get(csrfHeader))
	})
	u.mux.HandleFunc("GET /state", u.getState)
	u.mux.HandleFunc("POST /approvals/{id}", u.postAnswer)
	u.mux.HandleFunc("POST /pause", u.postPause)
	u.mux.HandleFunc("PUT /permissions/{id}", u.putPermission)
	u.mux.HandleFunc("DELETE /permissions/{id}", u.deletePermission)
	u.mux.HandleFunc("GET /calls/{id}", u.getCall)
	u.mux.HandleFunc("PUT /calls/{id}", u.putCall)
	return &u.mux
}

type approvalView struct {
	ID               string       `json:"id"`
	CreatedAt        string       `json:"createdAt"`
	ExpiresAt        string       `json:"expiresAt"`
	Client           string       `json:"client"`
	Server           string       `json:"server"`
	EnvironmentID    int64        `json:"environmentId"`
	Environment      string       `json:"environment"`
	Service          string       `json:"service"`
	Method           string       `json:"method"`
	Streaming        string       `json:"streaming"`
	Messages         []string     `json:"messages"` // text, so that the page can't change it by parsing it
	Headers          []callHeader `json:"headers"`
	RemovedHeaders   []string     `json:"removedHeaders"`
	Uses             []string     `json:"uses"`
	NewUses          []string     `json:"newUses"`
	Known            bool         `json:"known"`
	ShowValues       bool         `json:"showValues"`
	CredentialFields []string     `json:"credentialFields"`
	TimeoutSeconds   float64      `json:"timeoutSeconds"`
	MaxMessages      int          `json:"maxMessages"`
}

const timeFormat = "2006-01-02T15:04:05.000Z"

func (u *ui) getState(w http.ResponseWriter, r *http.Request) {
	waiting, paused := u.approve.list()
	perms, err := u.store.Permissions(r.Context(), u.host.ServerID)
	if err != nil {
		uiError(w, err)
		return
	}
	views := []approvalView{}
	for _, ap := range waiting {
		c := ap.call
		v := approvalView{
			ID: ap.id, CreatedAt: ap.createdAt.UTC().Format(timeFormat), ExpiresAt: ap.expires.UTC().Format(timeFormat),
			Client: c.client, Server: u.host.ServerID, EnvironmentID: c.environmentID, Environment: c.environment,
			Service: c.service, Method: c.method, Streaming: streaming(c.md),
			Messages: []string{}, Headers: c.headers, RemovedHeaders: slices.Concat([]string{}, c.removed),
			Uses: slices.Concat([]string{}, c.uses), NewUses: c.newUses(), Known: c.permission != nil,
			CredentialFields: credentialFields(c.md.GetOutputType()),
			TimeoutSeconds:   c.limits.Duration.Seconds(), MaxMessages: c.limits.Messages,
		}
		if c.permission != nil {
			v.ShowValues = c.permission.ShowValues
		}
		for _, m := range c.shown {
			v.Messages = append(v.Messages, indent(m))
		}
		views = append(views, v)
	}
	writeJSON(w, map[string]any{"paused": paused, "allowAll": u.allowAll, "clients": u.clients(), "approvals": views, "permissions": perms})
}

func (u *ui) postAnswer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Decision   string `json:"decision"`
		ShowValues bool   `json:"showValues"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	err := u.approve.answer(r.Context(), r.PathValue("id"), body.Decision, body.ShowValues)
	switch {
	case errors.Is(err, errNotWaiting):
		http.Error(w, err.Error(), http.StatusGone)
	case errors.Is(err, errBadDecision):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, storage.ErrEnvironmentChanged):
		http.Error(w, "The environment was renamed or deleted, so this can't be allowed for good. Allow it once, or deny it.", http.StatusConflict)
	case err != nil:
		uiError(w, err)
	case body.Decision == decisionDeny:
		writeJSON(w, map[string]string{"status": "denied"})
	default:
		writeJSON(w, map[string]string{"status": "allowed"})
	}
}

func (u *ui) postPause(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paused *bool `json:"paused"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Paused == nil {
		http.Error(w, "missing paused", http.StatusBadRequest)
		return
	}
	u.approve.setPaused(*body.Paused)
	writeJSON(w, map[string]bool{"paused": *body.Paused})
}

func (u *ui) putPermission(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ShowValues *bool `json:"showValues"`
	}
	id, ok := pathID(w, r)
	if !ok || !readJSON(w, r, &body) {
		return
	}
	if body.ShowValues == nil {
		http.Error(w, "missing showValues", http.StatusBadRequest)
		return
	}
	found, err := u.approve.setShowValues(r.Context(), id, *body.ShowValues)
	writeDone(w, found, err, "This permission doesn't exist anymore.")
}

func (u *ui) deletePermission(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		found, err := u.approve.removePermission(r.Context(), id)
		writeDone(w, found, err, "This permission doesn't exist anymore.")
	}
}

const answerGone = "The answer is no longer in memory."

func (u *ui) getCall(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, ok := u.answers.get(id)
	if !ok {
		http.Error(w, answerGone, http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"result": a.reply(true), "shared": a.showValues})
}

func (u *ui) putCall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Shared *bool `json:"shared"`
	}
	id, ok := pathID(w, r)
	if !ok || !readJSON(w, r, &body) {
		return
	}
	if body.Shared == nil {
		http.Error(w, "missing shared", http.StatusBadRequest)
		return
	}
	writeDone(w, u.answers.share(id, *body.Shared), nil, answerGone)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	b, err := marshal(v)
	if err != nil {
		uiError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(b)
}

func writeDone(w http.ResponseWriter, found bool, err error, notFound string) {
	switch {
	case err != nil:
		uiError(w, err)
	case !found:
		http.Error(w, notFound, http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func uiError(w http.ResponseWriter, err error) {
	internal.LogErrorf("assistant: %v", err)
	http.Error(w, "grpcui couldn't do this: "+err.Error(), http.StatusInternalServerError)
}

package mcpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/fullstorydev/grpcui/internal"
	"github.com/fullstorydev/grpcui/internal/upload"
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
	u.mux.HandleFunc("POST /approvals/{id}/file", u.postFile)
	u.mux.HandleFunc("POST /pause", u.postPause)
	u.mux.HandleFunc("PUT /permissions/{id}", u.putPermission)
	u.mux.HandleFunc("DELETE /permissions/{id}", u.deletePermission)
	u.mux.HandleFunc("GET /calls/{id}", u.getCall)
	u.mux.HandleFunc("PUT /calls/{id}", u.putCall)
	return &u.mux
}

// approvalView is what the user is shown. Kind says which of the fields it
// has: those of a call, Flow, Import, File or Upload.
type approvalView struct {
	ID     string       `json:"id"`
	Kind   string       `json:"kind"` // "call", "flow", "import", "file" or "upload"
	Flow   *flowView    `json:"flow,omitempty"`
	File   *fileView    `json:"file,omitempty"`
	Upload *uploadView  `json:"upload,omitempty"`
	Import []importView `json:"import,omitempty"`
	Saves  []saveView   `json:"saves,omitempty"`
	// Variables are secret variables of the assistant's environment.
	Variables        []variableView `json:"variables,omitempty"`
	CreatedAt        string         `json:"createdAt"`
	ExpiresAt        string         `json:"expiresAt"`
	Client           string         `json:"client"`
	Server           string         `json:"server"`
	EnvironmentID    int64          `json:"environmentId"`
	Environment      string         `json:"environment"`
	Service          string         `json:"service"`
	Method           string         `json:"method"`
	Streaming        string         `json:"streaming"`
	Messages         []string       `json:"messages"` // text, so that the page can't change it by parsing it
	Headers          []callHeader   `json:"headers"`
	RemovedHeaders   []string       `json:"removedHeaders"`
	Uses             []string       `json:"uses"`
	NewUses          []string       `json:"newUses"`
	Known            bool           `json:"known"`
	ShowValues       bool           `json:"showValues"`
	CredentialFields []string       `json:"credentialFields"`
	TimeoutSeconds   float64        `json:"timeoutSeconds"`
	MaxMessages      int            `json:"maxMessages"`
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
		v := approvalView{ID: ap.id, CreatedAt: ap.createdAt.UTC().Format(timeFormat), ExpiresAt: ap.expires.UTC().Format(timeFormat),
			Server: u.host.ServerID}
		ap.req.describe(&v)
		views = append(views, v)
	}
	writeJSON(w, map[string]any{"paused": paused, "allowAll": u.allowAll, "clients": u.clients(), "approvals": views, "permissions": perms})
}

func (c *preparedCall) describe(v *approvalView) {
	v.Kind = "call"
	v.Client, v.EnvironmentID, v.Environment = c.client, c.environmentID, c.environment
	v.Service, v.Method, v.Streaming = c.service, c.method, streaming(c.md)
	v.Messages, v.Headers, v.RemovedHeaders = []string{}, c.headers, slices.Concat([]string{}, c.removed)
	v.Uses, v.NewUses, v.Known, v.ShowValues = slices.Concat([]string{}, c.uses), c.newUses(), c.permission != nil, c.showsValues()
	v.CredentialFields = credentialFields(c.md.GetOutputType())
	v.TimeoutSeconds, v.MaxMessages = c.limits.Duration.Seconds(), c.limits.Messages
	for _, m := range c.shown {
		v.Messages = append(v.Messages, indent(m))
	}
	v.Variables = c.variables
	for _, s := range c.save {
		v.Saves = append(v.Saves, saveView{Variable: s.Variable, From: s.from(), Path: s.Path})
	}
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

// postFile takes a file that the user chose in the page, as the body.
func (u *ui) postFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name, err := url.PathUnescape(r.Header.Get("X-File-Name"))
	if err != nil || name == "" {
		http.Error(w, "missing X-File-Name", http.StatusBadRequest)
		return
	}
	if !u.approve.asksForFile(id) {
		http.Error(w, errNotWaiting.Error(), http.StatusGone)
		return
	}
	o, err := keepFile(name, upload.Moving(w, r).Body)
	if err != nil {
		uiError(w, err)
		return
	}
	if err := u.approve.giveFile(id, o); err != nil {
		o.close()
		http.Error(w, err.Error(), http.StatusGone)
		return
	}
	writeJSON(w, map[string]string{"status": "allowed"})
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

// saveView is a value of the answer that the assistant saves in a variable.
type saveView struct {
	Variable string `json:"variable"`
	From     string `json:"from"`
	Path     string `json:"path"`
}

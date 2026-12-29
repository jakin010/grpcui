package mcpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/fullstorydev/grpcui/internal"
	"github.com/fullstorydev/grpcui/storage"
)

const (
	maxWaiting = 5
	maxRunning = 8
	// maxFlowRuns counts those that wait for an answer too.
	maxFlowRuns = 10
	// pageGrace is how long a call waits for a page to be opened. A page
	// that is reloaded is gone for a moment.
	pageGrace = 5 * time.Second
	// slotWait is how long an allowed call waits for others to finish.
	slotWait = 10 * time.Second
)

// How a call was allowed, as kept in history.
const (
	approvedOnce   = "once"
	approvedAlways = "always"
	approvedByRule = "rule"
	approvedAll    = "all" // by Options.AllowAll
)

// Answers of the user.
const (
	decisionOnce   = "once"
	decisionAlways = "always"
	decisionDeny   = "deny"
)

var (
	errPaused       = &toolError{"paused", "The user has paused the assistant in grpcui. Nothing was sent."}
	errDenied       = &toolError{"denied", "The user denied this. Nothing was sent. Don't try again unless the user asks you to."}
	errBusy         = &toolError{"busy", "Too many calls are waiting or running. Nothing was sent. Wait for them to finish."}
	errNotWaiting   = errors.New("This call is no longer waiting.") //nolint:staticcheck // shown to the user
	errBadDecision  = errors.New("the decision must be once, always or deny")
	errCancelled    = errors.New("the call was cancelled")
	errServerClosed = errors.New("grpcui is shutting down")
)

// grant is the user's permission to send a call.
type grant struct {
	how        string
	showValues bool
	// file is one that the user chose instead of the one in a preparedFile.
	file *openFile
}

// request is something the user has to allow: a call, a run of a flow or an
// import. It never changes.
type request interface {
	// covered reports whether the user already allowed this, and showsValues
	// whether the assistant may then see values.
	covered() bool
	showsValues() bool
	// rule returns what to store when the user always allows this, or false if
	// they can't.
	rule() (storage.Permission, bool)
	// coveredBy reports whether a permission for the same thing covers this.
	coveredBy(perm storage.Permission) bool
	// describe fills in what the user is shown.
	describe(v *approvalView)
}

// approvals keeps the calls that wait for the user.
//
// Whoever removes a call from waiting, with mu held, decides what happens to
// it. That makes sure that a call has one outcome: one that timed out or was
// cancelled can't be allowed anymore.
type approvals struct {
	store   permissionStore
	target  string // of permissions
	events  *events
	all     bool // Options.AllowAll
	timeout time.Duration
	pageURL func() string
	grace   time.Duration

	mu      sync.Mutex
	waiting []*approval // oldest first
	paused  bool
	running map[*context.CancelCauseFunc]bool
	flows   map[*context.CancelCauseFunc]bool // runs of flows, also those that wait for an answer
	changes chan struct{}                     // closed and replaced when a call ends or on pause
}

// approval is a call that waits for the user.
type approval struct {
	id                 string
	req                request
	createdAt, expires time.Time
	result             chan outcome // has room for the one result
}

type outcome struct {
	grant
	err error
}

func newApprovals(store permissionStore, target string, ev *events, opts Options) *approvals {
	a := &approvals{store: store, target: target, events: ev, all: opts.AllowAll, timeout: opts.ApprovalTimeout, pageURL: opts.PageURL,
		grace: pageGrace, running: map[*context.CancelCauseFunc]bool{}, flows: map[*context.CancelCauseFunc]bool{}, changes: make(chan struct{})}
	if a.timeout <= 0 {
		a.timeout = defaultApprovalTimeout
	}
	return a
}

// refuse is called instead of ask for a call that can't be sent because of a
// secret's value. It returns what ask would for a valid call, unless there is
// a page where the user would have seen that one. If all calls are allowed, the
// assistant could learn as much from calls that are sent.
func (a *approvals) refuse(ctx context.Context, err error) error {
	a.mu.Lock()
	full := a.canStart(len(a.waiting) >= maxWaiting)
	a.mu.Unlock()
	if full != nil {
		return full
	}
	if a.all {
		return err
	}
	noPage := time.NewTimer(a.grace)
	defer noPage.Stop()
	select {
	case <-a.events.pageOpen():
		return err
	case <-noPage.C:
		return a.noPageError()
	case <-ctx.Done():
		return errCancelled
	}
}

// ask returns once the user allowed the call, or an error if they didn't.
func (a *approvals) ask(ctx context.Context, req request) (grant, error) {
	if a.all {
		return grant{how: approvedAll, showValues: true}, nil
	}
	if req.covered() {
		return grant{how: approvedByRule, showValues: req.showsValues()}, nil
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id) // never fails
	now := time.Now()
	ap := &approval{id: hex.EncodeToString(id), req: req, createdAt: now, expires: now.Add(a.timeout), result: make(chan outcome, 1)}

	a.mu.Lock()
	if err := a.canStart(len(a.waiting) >= maxWaiting); err != nil {
		a.mu.Unlock()
		return grant{}, err
	}
	a.waiting = append(a.waiting, ap)
	a.mu.Unlock()
	a.events.publish(topicState)

	timeout := time.NewTimer(a.timeout)
	defer timeout.Stop()
	noPage := time.NewTimer(a.grace)
	defer noPage.Stop()
	pageOpen := a.events.pageOpen()
	for {
		var err error
		select {
		case o := <-ap.result:
			return o.grant, o.err
		case <-pageOpen:
			// closing it again doesn't matter: the user knows of the call
			pageOpen = nil
			noPage.Stop()
			continue
		case <-noPage.C:
			if pageOpen == nil || isClosed(pageOpen) {
				continue
			}
			err = a.noPageError()
		case <-timeout.C:
			err = toolErrorf("approval_timeout", "Nobody answered within %g seconds, so nothing was sent. "+
				"Tell the user a call is waiting for their OK in grpcui, and try again when they're ready.", a.timeout.Seconds())
		case <-ctx.Done():
			err = errCancelled
		}
		if a.take(ap) {
			a.events.publish(topicState)
			return grant{}, err
		}
		// it was answered at the same time
		o := <-ap.result
		return o.grant, o.err
	}
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func (a *approvals) noPageError() error {
	where := "Ask them to open the grpcui page and try again."
	if a.pageURL != nil {
		if u := a.pageURL(); u != "" {
			where = "Ask them to open " + u + " and try again."
		}
	}
	return &toolError{"no_page_open", "Nothing was sent. The user has to allow this call in grpcui, but no grpcui page is open. " + where}
}

// canStart must be called with mu held.
func (a *approvals) canStart(full bool) error {
	switch {
	case a.paused:
		return errPaused
	case full:
		return errBusy
	}
	return nil
}

// take removes a waiting call. It returns false if it isn't waiting anymore.
func (a *approvals) take(ap *approval) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.takeLocked(ap)
}

func (a *approvals) takeLocked(ap *approval) bool {
	i := slices.Index(a.waiting, ap)
	if i < 0 {
		return false
	}
	a.waiting = slices.Delete(a.waiting, i, i+1)
	return true
}

// begin is called right before a call is sent. It returns an error if the
// call must not be sent after all. The context it returns is also cancelled
// when the user pauses the assistant; done must be called after the call.
func (a *approvals) begin(ctx context.Context) (running context.Context, done func(), err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	late := time.NewTimer(slotWait)
	defer late.Stop()
	for !a.paused && ctx.Err() == nil && len(a.running) >= maxRunning {
		changes := a.changes
		a.mu.Unlock()
		timedOut := false
		select {
		case <-changes:
		case <-ctx.Done():
		case <-late.C:
			timedOut = true
		}
		a.mu.Lock()
		if timedOut {
			break
		}
	}
	if ctx.Err() != nil {
		return nil, nil, errCancelled
	}
	if err := a.canStart(len(a.running) >= maxRunning); err != nil {
		return nil, nil, err
	}
	running, cancel := context.WithCancelCause(ctx)
	a.running[&cancel] = true
	return running, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.running, &cancel)
		a.changedCalls()
		cancel(nil)
	}, nil
}

// follow returns a context for a run of a flow, which is cancelled when the
// user pauses the assistant. done must be called after the run.
func (a *approvals) follow() (running context.Context, done func(), err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.canStart(len(a.flows) >= maxFlowRuns); err != nil {
		return nil, nil, err
	}
	running, cancel := context.WithCancelCause(context.Background())
	a.flows[&cancel] = true
	return running, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.flows, &cancel)
		cancel(nil)
	}, nil
}

// The methods below are for the web UI only.

// answer allows or denies a waiting call.
func (a *approvals) answer(ctx context.Context, id, decision string, showValues bool) error {
	if decision != decisionOnce && decision != decisionAlways && decision != decisionDeny {
		return errBadDecision
	}
	if err := a.answerLocked(ctx, id, decision, showValues); err != nil {
		return err
	}
	a.events.publish(topicState)
	return nil
}

func (a *approvals) answerLocked(ctx context.Context, id, decision string, showValues bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	i := slices.IndexFunc(a.waiting, func(ap *approval) bool { return ap.id == id })
	if i < 0 {
		return errNotWaiting
	}
	ap := a.waiting[i]
	switch decision {
	case decisionDeny:
		a.takeLocked(ap)
		ap.result <- outcome{err: errDenied}
	case decisionOnce:
		a.takeLocked(ap)
		ap.result <- outcome{grant: grant{how: approvedOnce, showValues: showValues}}
	case decisionAlways:
		// mu stays locked, so that the call can't end otherwise after the
		// permission was stored. If that fails, it keeps waiting.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		rule, ok := ap.req.rule()
		if !ok {
			return errBadDecision
		}
		rule.Target, rule.ShowValues = a.target, showValues
		perm, err := a.store.Allow(ctx, rule)
		if err != nil {
			return err
		}
		a.takeLocked(ap)
		ap.result <- outcome{grant: grant{how: approvedAlways, showValues: showValues}}
		// others that it covers don't need an answer anymore
		for _, other := range slices.Clone(a.waiting) {
			o, ok := other.req.rule()
			if !ok || o.Service != perm.Service || o.Method != perm.Method || o.EnvironmentID != perm.EnvironmentID || o.Environment != perm.Environment {
				continue
			}
			if other.req.coveredBy(perm) {
				a.takeLocked(other)
				other.result <- outcome{grant: grant{how: approvedByRule, showValues: perm.ShowValues}}
			}
		}
	}
	return nil
}

// asksForFile reports whether a call with this id waits for a file.
func (a *approvals) asksForFile(id string) bool {
	waiting, _ := a.list()
	return slices.ContainsFunc(waiting, func(ap *approval) bool {
		_, ok := ap.req.(*preparedFile)
		return ok && ap.id == id
	})
}

// giveFile answers a preparedFile with another file, which the user chose in
// the page.
func (a *approvals) giveFile(id string, o *openFile) error {
	a.mu.Lock()
	i := slices.IndexFunc(a.waiting, func(ap *approval) bool { return ap.id == id })
	if i < 0 {
		a.mu.Unlock()
		return errNotWaiting
	}
	ap := a.waiting[i]
	if _, ok := ap.req.(*preparedFile); !ok {
		a.mu.Unlock()
		return errBadDecision
	}
	a.takeLocked(ap)
	ap.result <- outcome{grant: grant{how: approvedOnce, file: o}}
	a.mu.Unlock()
	a.events.publish(topicState)
	return nil
}

// setPaused stops or resumes the assistant. Pausing ends all its calls.
func (a *approvals) setPaused(paused bool) {
	a.mu.Lock()
	changed := a.paused != paused
	a.paused = paused
	if paused {
		a.endAll(errPaused)
	}
	a.mu.Unlock()
	if changed {
		a.events.publish(topicState)
	}
}

// changedCalls wakes calls that wait for others. mu must be held.
func (a *approvals) changedCalls() {
	close(a.changes)
	a.changes = make(chan struct{})
}

// endAll must be called with mu held.
func (a *approvals) endAll(why error) {
	for _, ap := range a.waiting {
		ap.result <- outcome{err: why}
	}
	a.waiting = nil
	a.changedCalls()
	for cancel := range a.running {
		(*cancel)(why)
	}
	for cancel := range a.flows {
		(*cancel)(why)
	}
}

func (a *approvals) close() {
	a.mu.Lock()
	a.paused = true
	a.endAll(errServerClosed)
	a.mu.Unlock()
}

func (a *approvals) list() (waiting []*approval, paused bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.waiting), a.paused
}

func (a *approvals) setShowValues(ctx context.Context, id int64, show bool) (bool, error) {
	return a.changed(a.store.SetShowValues(ctx, a.target, id, show))
}

func (a *approvals) removePermission(ctx context.Context, id int64) (bool, error) {
	return a.changed(a.store.RemovePermission(ctx, a.target, id))
}

func (a *approvals) changed(ok bool, err error) (bool, error) {
	if err != nil {
		internal.LogErrorf("failed to change a permission of the assistant: %v", err)
	} else if ok {
		a.events.publish(topicState)
	}
	return ok, err
}

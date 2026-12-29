package mcpserver

import (
	"net/http"
	"slices"
	"sync"
	"time"
)

// Topics of events. They say what changed; pages then fetch it.
const (
	topicHello    = "hello"
	topicState    = "state"
	topicHistory  = "history"
	topicSettings = "settings"
	topicLibrary  = "library"
	topicReplaced = "replaced"
	topicPing     = "ping"
)

const (
	pingInterval = 15 * time.Second
	// Browsers allow six connections per host, shared by all tabs. This
	// leaves two for everything else.
	maxStreamsPerBrowser = 4
	eventWriteTimeout    = 20 * time.Second
)

// events tells open pages what changed.
type events struct {
	mu      sync.Mutex
	streams []*eventStream // oldest first
	// open is closed while there is a stream.
	open   chan struct{}
	closed chan struct{} // closed by close
}

type eventStream struct {
	browser  string
	mu       sync.Mutex
	pending  []string // unique
	wake     chan struct{}
	replaced chan struct{}
}

func newEvents() *events {
	return &events{open: make(chan struct{}), closed: make(chan struct{})}
}

// publish never blocks: topics that a page hasn't been told of are merged.
func (e *events) publish(topics ...string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, s := range e.streams {
		s.mu.Lock()
		for _, t := range topics {
			if !slices.Contains(s.pending, t) {
				s.pending = append(s.pending, t)
			}
		}
		s.mu.Unlock()
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
}

// pageOpen returns a channel that is closed once a page is open.
func (e *events) pageOpen() <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.open
}

func (e *events) add(browser string) *eventStream {
	s := &eventStream{browser: browser, wake: make(chan struct{}, 1), replaced: make(chan struct{})}
	e.mu.Lock()
	defer e.mu.Unlock()
	count := 1
	for i := len(e.streams) - 1; i >= 0; i-- {
		if old := e.streams[i]; old.browser == browser {
			if count++; count > maxStreamsPerBrowser {
				close(old.replaced)
				e.streams = slices.Delete(e.streams, i, i+1)
			}
		}
	}
	if len(e.streams) == 0 {
		close(e.open)
	}
	e.streams = append(e.streams, s)
	return s
}

func (e *events) remove(s *eventStream) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if i := slices.Index(e.streams, s); i >= 0 {
		e.streams = slices.Delete(e.streams, i, i+1)
		if len(e.streams) == 0 {
			e.open = make(chan struct{})
		}
	}
}

func (e *events) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	select {
	case <-e.closed:
	default:
		close(e.closed)
	}
}

// serve sends events until the page goes away. browser identifies the
// browser that the page is in.
func (e *events) serve(w http.ResponseWriter, r *http.Request, browser string) {
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	send := func(topics ...string) bool {
		// not all writers support deadlines; those that do shouldn't let a
		// connection that is gone count as an open page for long
		_ = rc.SetWriteDeadline(time.Now().Add(eventWriteTimeout))
		for _, t := range topics {
			if _, err := w.Write([]byte(`{"type":"` + t + "\"}\n")); err != nil {
				return false
			}
		}
		return rc.Flush() == nil
	}

	s := e.add(browser)
	defer e.remove(s)
	defer func() { _ = rc.SetWriteDeadline(time.Time{}) }()
	if !send(topicHello) {
		return
	}
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		topics := []string{topicPing}
		select {
		case <-r.Context().Done():
			return
		case <-e.closed:
			return
		case <-s.replaced:
			send(topicReplaced)
			return
		case <-s.wake:
			s.mu.Lock()
			topics, s.pending = s.pending, nil
			s.mu.Unlock()
		case <-ping.C:
		}
		if !send(topics...) {
			return
		}
	}
}

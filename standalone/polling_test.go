package standalone

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jhump/protoreflect/desc"
	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/fullstorydev/grpcui"
)

func TestServerPolling(t *testing.T) {
	health, err := desc.WrapFile(grpc_health_v1.File_grpc_health_v1_health_proto)
	if err != nil {
		t.Fatal(err)
	}

	var up atomic.Bool
	var reloads atomic.Int32
	var mu sync.Mutex
	var probeTimes []time.Time
	probe := func(ctx context.Context) error {
		mu.Lock()
		probeTimes = append(probeTimes, time.Now())
		mu.Unlock()
		if up.Load() {
			return nil
		}
		return errors.New("connection refused")
	}
	reload := func(ctx context.Context) ([]*desc.MethodDescriptor, []*desc.FileDescriptor, error) {
		if !up.Load() {
			return nil, nil, errors.New("server unreachable")
		}
		reloads.Add(1)
		return methodsOf(t, health), []*desc.FileDescriptor{health}, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const whenUp, whenDown = 300 * time.Millisecond, 20 * time.Millisecond
	// starts while the server is down, with no methods
	h := Handler(nil, "localhost:1234", nil, nil, WithSchemaReloader(reload), WithServerPolling(ctx, probe, whenUp, whenDown))

	get := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("GET %s: status %d: %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	status := func() grpcui.WebFormStatus {
		t.Helper()
		var st grpcui.WebFormStatus
		if err := json.Unmarshal([]byte(get("/status")), &st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	waitFor := func(what string, cond func(grpcui.WebFormStatus) bool) grpcui.WebFormStatus {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			st := status()
			if cond(st) {
				return st
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s; status %+v", what, st)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	probesIn := func(d time.Duration) int {
		mu.Lock()
		before := len(probeTimes)
		mu.Unlock()
		time.Sleep(d)
		mu.Lock()
		defer mu.Unlock()
		return len(probeTimes) - before
	}

	index := get("/")
	if !strings.Contains(index, `"statusURI":"status"`) || !strings.Contains(index, `"schemaVersion":1`) {
		t.Fatal("index should poll the status and give the schema version")
	}

	st := waitFor("server down", func(st grpcui.WebFormStatus) bool { return st.State == "down" })
	if st.Error != "connection refused" || st.SchemaVersion != 1 {
		t.Fatalf("down status: %+v", st)
	}
	// polls often while the server is down
	if n := probesIn(200 * time.Millisecond); n < 4 {
		t.Fatalf("only %d probes in 200ms while down", n)
	}

	up.Store(true)
	st = waitFor("server up", func(st grpcui.WebFormStatus) bool { return st.State == "up" })
	if st.SchemaVersion != 2 || reloads.Load() != 1 {
		t.Fatalf("server came up: status %+v, %d reloads; want version 2 and 1 reload", st, reloads.Load())
	}
	if schema := get("/schema"); !strings.Contains(schema, "grpc.health.v1.Health") {
		t.Fatalf("schema after server came up: %s", schema)
	}
	if !strings.Contains(get("/"), `"schemaVersion":2`) {
		t.Fatal("index should give the new schema version")
	}
	// polls rarely while it's up, and doesn't reload while it stays up
	if n := probesIn(400 * time.Millisecond); n > 2 {
		t.Fatalf("%d probes in 400ms while up", n)
	}
	if reloads.Load() != 1 {
		t.Fatalf("%d reloads while the server stayed up", reloads.Load())
	}

	// going down and up again reloads again
	up.Store(false)
	waitFor("server down again", func(st grpcui.WebFormStatus) bool { return st.State == "down" })
	up.Store(true)
	st = waitFor("server up again", func(st grpcui.WebFormStatus) bool { return st.State == "up" })
	if st.SchemaVersion != 3 || reloads.Load() != 2 {
		t.Fatalf("server came up again: status %+v, %d reloads", st, reloads.Load())
	}
}

func TestServerPollingInitiallyUp(t *testing.T) {
	health, err := desc.WrapFile(grpc_health_v1.File_grpc_health_v1_health_proto)
	if err != nil {
		t.Fatal(err)
	}
	var reloads, probes atomic.Int32
	reload := func(ctx context.Context) ([]*desc.MethodDescriptor, []*desc.FileDescriptor, error) {
		reloads.Add(1)
		return methodsOf(t, health), []*desc.FileDescriptor{health}, nil
	}
	probe := func(ctx context.Context) error {
		probes.Add(1)
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// whenUp of zero: stop polling once the server is up
	Handler(nil, "localhost:1234", methodsOf(t, health), []*desc.FileDescriptor{health},
		WithSchemaReloader(reload), WithServerPolling(ctx, probe, 0, 10*time.Millisecond))
	time.Sleep(100 * time.Millisecond)
	if probes.Load() != 1 || reloads.Load() != 0 {
		t.Fatalf("%d probes and %d reloads; want 1 probe and no reload of the schema loaded at start", probes.Load(), reloads.Load())
	}
}

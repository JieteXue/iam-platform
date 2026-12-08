package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
)

// /public/status is unauthenticated and fans out to Keycloak plus every
// configured probe. It must (a) run probes concurrently — one slow platform
// cannot serialise the others — and (b) answer repeat views from a short cache
// instead of re-probing on every request.
func TestPublicStatusProbesConcurrentlyAndCaches(t *testing.T) {
	env := newPlatformAdminEnv(t)

	arrived := make(chan struct{}, 2)
	release := make(chan struct{})
	var hits int32
	probe := func(name string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			atomic.AddInt32(&hits, 1)
			arrived <- struct{}{}
			<-release
			w.WriteHeader(http.StatusOK)
		}))
	}
	a, b := probe("a"), probe("b")
	t.Cleanup(a.Close)
	t.Cleanup(b.Close)

	auth, err := authn.New(context.Background(), config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	h := NewWithOptions(env.st, auth, Options{StatusProbes: "slow-a=" + a.URL + ",slow-b=" + b.URL})

	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/public/status", nil))
	}()

	// If the probes ran one after another the second would never start while
	// the first waits on release, and this loop would time out.
	for i := 0; i < 2; i++ {
		select {
		case <-arrived:
		case <-time.After(3 * time.Second):
			close(release)
			t.Fatal("status probes did not start concurrently")
		}
	}
	close(release)
	<-done

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	if got := atomic.LoadInt32(&hits); got != 2 {
		t.Fatalf("probe hits = %d, want 2", got)
	}

	// A second view within the TTL must not touch the probes again.
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v1/public/status", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("cached status = %d", rec2.Code)
	}
	select {
	case <-arrived:
		t.Fatal("status probes ran again inside the cache TTL")
	case <-time.After(150 * time.Millisecond):
	}
}

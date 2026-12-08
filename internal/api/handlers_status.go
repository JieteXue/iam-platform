package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
)

// statusCacheTTL bounds how often the status page can fan out to Keycloak and
// the external probes it is configured with. The endpoint is public, so without
// this a handful of open tabs would hammer every dependency.
const statusCacheTTL = 10 * time.Second

type statusSnapshot struct {
	at   time.Time
	body map[string]any
}

// publicStatus is a machine-readable and human-readable health summary for every
// IAM dependency. It is unauthenticated and deliberately shallow: no data leaks.
// Results are cached for statusCacheTTL so a burst of viewers costs one probe.
func (s *Server) publicStatus(w http.ResponseWriter, r *http.Request) {
	if body := s.cachedStatus(); body != nil {
		writeJSON(w, http.StatusOK, body)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	body := s.collectStatus(ctx)
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) cachedStatus() map[string]any {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	if s.statusCache == nil || time.Since(s.statusCache.at) > statusCacheTTL {
		return nil
	}
	return s.statusCache.body
}

func (s *Server) storeStatus(body map[string]any) {
	s.statusMu.Lock()
	s.statusCache = &statusSnapshot{at: time.Now(), body: body}
	s.statusMu.Unlock()
}

// collectStatus probes every dependency concurrently: one slow dependency (a
// 4 s Keycloak discovery, a hung platform probe) no longer serialises the rest,
// and the shared 5 s context bounds the total.
func (s *Server) collectStatus(ctx context.Context) map[string]any {
	type result struct {
		name string
		val  any
		ok   bool
	}
	results := make(chan result, 6+len(s.statusProbes))
	var wg sync.WaitGroup
	spawn := func(name string, fn func(context.Context) (any, bool)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			val, ok := fn(ctx)
			results <- result{name: name, val: val, ok: ok}
		}()
	}

	spawn("database", func(ctx context.Context) (any, bool) {
		start := time.Now()
		err := s.store.Ping(ctx)
		status := "ok"
		if err != nil {
			status = "down"
		}
		return map[string]any{"status": status, "latency_ms": time.Since(start).Milliseconds()}, err == nil
	})

	spawn("keycloak", func(ctx context.Context) (any, bool) {
		if s.oidcIssuer == "" {
			return map[string]any{"status": "disabled", "latency_ms": int64(0)}, true
		}
		start := time.Now()
		status := "ok"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.oidcIssuer+"/.well-known/openid-configuration", nil)
		if err != nil {
			status = "down"
		} else {
			resp, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
			if err != nil || resp.StatusCode != http.StatusOK {
				status = "down"
			}
			if resp != nil {
				resp.Body.Close()
			}
		}
		return map[string]any{"status": status, "latency_ms": time.Since(start).Milliseconds()}, status == "ok"
	})

	spawn("cache", func(ctx context.Context) (any, bool) {
		if !s.cacheEnabled {
			return map[string]any{"status": "disabled"}, true
		}
		if err := s.cache.Set(ctx, "status:probe", []byte("1"), 5*time.Second); err != nil {
			return map[string]any{"status": "down"}, false
		}
		if _, _, err := s.cache.Get(ctx, "status:probe"); err != nil {
			return map[string]any{"status": "down"}, false
		}
		return map[string]any{"status": "ok"}, true
	})

	spawn("outbox", func(ctx context.Context) (any, bool) {
		outbox := map[string]any{"status": "ok", "pending": 0, "failed": 0}
		counts, err := s.store.OutboxStatusCounts(ctx)
		if err != nil {
			outbox["status"] = "down"
			return outbox, false
		}
		outbox["pending"] = counts["pending"] + counts["processing"]
		outbox["failed"] = counts["failed"]
		if counts["failed"] > 0 {
			outbox["status"] = "degraded"
			return outbox, false
		}
		return outbox, true
	})

	for _, probe := range s.statusProbes {
		probe := probe
		spawn(probe.Name, func(ctx context.Context) (any, bool) {
			start := time.Now()
			status := "ok"
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, probe.URL, nil)
			if err != nil {
				status = "down"
			} else {
				resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
				if err != nil || resp.StatusCode >= 500 {
					status = "down"
				}
				if resp != nil {
					resp.Body.Close()
				}
			}
			return map[string]any{"status": status, "latency_ms": time.Since(start).Milliseconds()}, status == "ok"
		})
	}

	go func() { wg.Wait(); close(results) }()

	components := map[string]any{}
	ok := true
	for res := range results {
		components[res.name] = res.val
		if !res.ok {
			ok = false
		}
	}

	overall := "ok"
	if !ok {
		overall = "degraded"
	}
	body := map[string]any{
		"status":     overall,
		"checked_at": time.Now().UTC().Format(time.RFC3339),
		"components": components,
	}
	s.storeStatus(body)
	return body
}

type statusProbe struct {
	Name string
	URL  string
}

func parseStatusProbes(raw string) []statusProbe {
	out := []statusProbe{}
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			continue
		}
		out = append(out, statusProbe{Name: strings.TrimSpace(parts[0]), URL: strings.TrimSpace(parts[1])})
	}
	return out
}

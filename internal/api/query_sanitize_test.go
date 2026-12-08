package api

import (
	"net/http"
	"testing"
)

// A NUL byte in a search string used to reach ILIKE and fail as a 500
// (PostgreSQL rejects 0x00 in text). The middleware drops it, so the endpoint
// answers a normal list instead.
func TestSearchIgnoresNulBytes(t *testing.T) {
	env := newPlatformAdminEnv(t)
	for _, path := range []string{
		"/api/v1/users?q=%00",
		"/api/v1/users?q=ali%00ce",
		"/api/v1/audit-logs?q=%00",
		"/api/v1/groups?q=%00",
	} {
		rec := env.do(http.MethodGet, path, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/store"
)

func notifyProviderTestHandler(t *testing.T, env *platformAdminEnv) http.Handler {
	t.Helper()
	auth, err := authn.New(context.Background(), config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	s := &Server{store: env.st, auth: auth}
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(s.auth.RequireAdmin)
			s.notifyProviderRoutes(r)
		})
	})
	return r
}

func doNotifyProviderRequest(t *testing.T, handler http.Handler, method, path string, body any, actor string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if actor != "" {
		req.Header.Set("X-IAM-Dev-User", actor)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// TestNotifyProviderStore exercises the store contract through the same test
// database as the API tests: CRUD, uniqueness, password redaction and the
// platform > global resolution order.
func TestNotifyProviderStore(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	ctx := context.Background()
	platformID := uuid.MustParse("22222222-2222-4222-8222-000000000002")
	suffix := uuid.NewString()[:8]
	globalName := "global-" + suffix
	platformName := "platform-" + suffix

	global, err := env.st.CreateNotifyProvider(ctx, store.CreateNotifyProviderInput{
		Name: globalName,
		Config: store.NotifyProviderConfigInput{
			Host: "smtp.global.test", Port: 587, Username: "global-user", Password: "global-secret",
			From: "IAM <iam@global.test>", TLS: "starttls",
		},
	}, "store-test")
	if err != nil {
		t.Fatalf("create global: %v", err)
	}
	platform, err := env.st.CreateNotifyProvider(ctx, store.CreateNotifyProviderInput{
		Name:       platformName,
		PlatformID: &platformID,
		Config: store.NotifyProviderConfigInput{
			Host: "smtp.platform.test", Port: 465, Password: "platform-secret",
			From: "platform@example.test", TLS: "implicit",
		},
	}, "store-test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	if global.Config.Password != "global-secret" || platform.Config.Password != "platform-secret" {
		t.Fatalf("internal get should retain passwords")
	}

	// Names are globally unique.
	if _, err := env.st.CreateNotifyProvider(ctx, store.CreateNotifyProviderInput{
		Name: globalName,
		Config: store.NotifyProviderConfigInput{
			Host: "smtp.other.test", Port: 25, From: "other@example.test", TLS: "none",
		},
	}, "store-test"); err == nil {
		t.Fatalf("duplicate name should conflict")
	}

	views, err := env.st.ListNotifyProviders(ctx, nil)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	var seenGlobal, seenPlatform bool
	for _, v := range views {
		if v.Config.Password != "" {
			t.Fatalf("password leaked through view: %+v", v)
		}
		if v.Name == globalName {
			seenGlobal = true
			if !v.PasswordSet {
				t.Fatalf("global password_set should be true")
			}
		}
		if v.Name == platformName {
			seenPlatform = true
			if !v.PasswordSet || v.PlatformID == nil || *v.PlatformID != platformID {
				t.Fatalf("unexpected platform view: %+v", v)
			}
		}
	}
	if !seenGlobal || !seenPlatform {
		t.Fatalf("list missing providers: global=%v platform=%v", seenGlobal, seenPlatform)
	}
	onlyPlatform, err := env.st.ListNotifyProviders(ctx, &platformID)
	if err != nil {
		t.Fatalf("list platform: %v", err)
	}
	if len(onlyPlatform) != 1 || onlyPlatform[0].Name != platformName {
		t.Fatalf("platform list leaked globals: %+v", onlyPlatform)
	}

	// Platform-specific wins, then global, then nil.
	p, err := env.st.ResolveNotifyProvider(ctx, &platformID)
	if err != nil || p == nil || p.ID != platform.ID {
		t.Fatalf("resolve platform: %+v err=%v", p, err)
	}
	disabled := false
	if _, err := env.st.UpdateNotifyProvider(ctx, platform.ID, store.UpdateNotifyProviderInput{Enabled: &disabled}, "store-test"); err != nil {
		t.Fatalf("disable platform: %v", err)
	}
	p, err = env.st.ResolveNotifyProvider(ctx, &platformID)
	if err != nil || p == nil || p.ID != global.ID {
		t.Fatalf("resolve fallback to global: %+v err=%v", p, err)
	}
	otherPlatform := uuid.MustParse("22222222-2222-4222-8222-000000000003")
	p, err = env.st.ResolveNotifyProvider(ctx, &otherPlatform)
	if err != nil || p == nil || p.ID != global.ID {
		t.Fatalf("resolve other platform should use global: %+v err=%v", p, err)
	}

	// PATCH without a password preserves it; clear_password removes it.
	newName := "renamed-" + suffix
	updated, err := env.st.UpdateNotifyProvider(ctx, platform.ID, store.UpdateNotifyProviderInput{Name: &newName}, "store-test")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if updated.Config.Password != "platform-secret" {
		t.Fatalf("rename dropped the password")
	}
	cleared, err := env.st.UpdateNotifyProvider(ctx, platform.ID, store.UpdateNotifyProviderInput{ClearPassword: true}, "store-test")
	if err != nil {
		t.Fatalf("clear password: %v", err)
	}
	if cleared.Config.Password != "" || cleared.View().PasswordSet {
		t.Fatalf("clear_password did not clear the credential: %+v", cleared)
	}

	for _, id := range []uuid.UUID{global.ID, platform.ID} {
		if err := env.st.DeleteNotifyProvider(ctx, id, "store-test"); err != nil {
			t.Fatalf("delete %s: %v", id, err)
		}
	}
	if _, err := env.st.GetNotifyProvider(ctx, global.ID); err != store.ErrNotFound {
		t.Fatalf("deleted provider should be not found, got %v", err)
	}
}

func TestNotifyProviderAPI(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	handler := notifyProviderTestHandler(t, env)
	suffix := uuid.NewString()[:8]

	host, port, messages, smtpErrs := startFakeSMTP(t)
	rec := doNotifyProviderRequest(t, handler, http.MethodPost, "/api/v1/notify-providers", map[string]any{
		"name": "smtp-" + suffix,
		"config": map[string]any{
			"host": host, "port": port, "from": "IAM <iam@example.test>", "tls": "none",
			"username": "", "password": "",
		},
	}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeInto[struct {
		ID          uuid.UUID `json:"id"`
		PasswordSet bool      `json:"password_set"`
	}](t, rec)
	if created.ID == uuid.Nil {
		t.Fatalf("missing id")
	}
	if strings.Contains(rec.Body.String(), `"password"`) {
		t.Fatalf("create response leaked password field: %s", rec.Body.String())
	}

	// List uses items+total and redacts credentials.
	rec = doNotifyProviderRequest(t, handler, http.MethodGet, "/api/v1/notify-providers", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("unexpected list: %+v", list)
	}
	if _, leaked := list.Items[0]["password"]; leaked {
		t.Fatalf("list leaked password: %+v", list.Items[0])
	}
	if _, ok := list.Items[0]["password_set"]; !ok {
		t.Fatalf("list missing password_set: %+v", list.Items[0])
	}

	// Test send succeeds against the minimal SMTP server.
	rec = doNotifyProviderRequest(t, handler, http.MethodPost, "/api/v1/notify-providers/"+created.ID.String()+"/test",
		map[string]any{"to": "receiver@example.test"}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("test send: %d %s", rec.Code, rec.Body.String())
	}
	result := decodeInto[struct {
		OK         bool   `json:"ok"`
		Error      string `json:"error"`
		DurationMS int64  `json:"duration_ms"`
	}](t, rec)
	if !result.OK || result.Error != "" {
		t.Fatalf("test send failed: %+v", result)
	}
	select {
	case msg := <-messages:
		if !strings.Contains(msg, "Subject: IAM notification provider test") {
			t.Fatalf("unexpected message: %s", msg)
		}
	case err := <-smtpErrs:
		t.Fatalf("fake SMTP: %v", err)
	}

	// A refused connection is reported in-band, not as a 5xx.
	deadPort := unusedPort(t)
	rec = doNotifyProviderRequest(t, handler, http.MethodPost, "/api/v1/notify-providers", map[string]any{
		"name": "unreachable-" + suffix,
		"config": map[string]any{
			"host": "127.0.0.1", "port": deadPort, "from": "iam@example.test", "tls": "none",
		},
	}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create unreachable: %d %s", rec.Code, rec.Body.String())
	}
	unreachable := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, rec)
	rec = doNotifyProviderRequest(t, handler, http.MethodPost, "/api/v1/notify-providers/"+unreachable.ID.String()+"/test",
		map[string]any{"to": "receiver@example.test"}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unreachable test: want 200, got %d %s", rec.Code, rec.Body.String())
	}
	failed := decodeInto[struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}](t, rec)
	if failed.OK || failed.Error == "" {
		t.Fatalf("unreachable test should report ok=false: %+v", failed)
	}

	// Validation and duplicate names map to 422/409.
	rec = doNotifyProviderRequest(t, handler, http.MethodPost, "/api/v1/notify-providers", map[string]any{
		"name": "bad-" + suffix,
		"config": map[string]any{
			"host": "", "port": 70000, "from": "not-an-email", "tls": "ssl",
		},
	}, "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid provider: want 422, got %d %s", rec.Code, rec.Body.String())
	}
	rec = doNotifyProviderRequest(t, handler, http.MethodPost, "/api/v1/notify-providers", map[string]any{
		"name": "smtp-" + suffix,
		"config": map[string]any{
			"host": host, "port": port, "from": "iam@example.test", "tls": "none",
		},
	}, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate: want 409, got %d %s", rec.Code, rec.Body.String())
	}

	// PATCH preserves a stored password unless clear_password is set.
	rec = doNotifyProviderRequest(t, handler, http.MethodPatch, "/api/v1/notify-providers/"+created.ID.String(),
		map[string]any{"config": map[string]any{
			"host": host, "port": port, "from": "IAM <iam@example.test>", "tls": "none", "password": "s3cret",
		}}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("update password: %d %s", rec.Code, rec.Body.String())
	}
	rec = doNotifyProviderRequest(t, handler, http.MethodPatch, "/api/v1/notify-providers/"+created.ID.String(),
		map[string]any{"config": map[string]any{
			"host": host, "port": port, "from": "IAM <iam@example.test>", "tls": "none",
		}}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("update preserve: %d %s", rec.Code, rec.Body.String())
	}
	got := decodeInto[struct {
		PasswordSet bool `json:"password_set"`
	}](t, rec)
	if !got.PasswordSet {
		t.Fatalf("empty password should preserve the stored one")
	}
	rec = doNotifyProviderRequest(t, handler, http.MethodPatch, "/api/v1/notify-providers/"+created.ID.String(),
		map[string]any{"clear_password": true}, "")
	cleared := decodeInto[struct {
		PasswordSet bool `json:"password_set"`
	}](t, rec)
	if rec.Code != http.StatusOK || cleared.PasswordSet {
		t.Fatalf("clear_password: %d %s", rec.Code, rec.Body.String())
	}

	for _, id := range []uuid.UUID{created.ID, unreachable.ID} {
		rec = doNotifyProviderRequest(t, handler, http.MethodDelete, "/api/v1/notify-providers/"+id.String(), nil, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("delete %s: %d %s", id, rec.Code, rec.Body.String())
		}
	}
	if rec = doNotifyProviderRequest(t, handler, http.MethodGet, "/api/v1/notify-providers/"+created.ID.String(), nil, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get deleted: want 404, got %d", rec.Code)
	}
}

// startFakeSMTP implements just enough of RFC 5321 for net/smtp's plain-text
// path (no STARTTLS/AUTH). It returns the captured DATA payload.
func startFakeSMTP(t *testing.T) (string, int, <-chan string, <-chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	addr := ln.Addr().(*net.TCPAddr)
	messages := make(chan string, 1)
	errs := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			errs <- err
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		if _, err := fmt.Fprintf(conn, "220 localhost ESMTP test\r\n"); err != nil {
			errs <- err
			return
		}
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				errs <- err
				return
			}
			cmd := strings.TrimRight(line, "\r\n")
			upper := strings.ToUpper(cmd)
			switch {
			case strings.HasPrefix(upper, "EHLO"):
				_, err = fmt.Fprint(conn, "250-localhost\r\n250 HELP\r\n")
			case strings.HasPrefix(upper, "HELO"):
				_, err = fmt.Fprint(conn, "250 localhost\r\n")
			case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"),
				strings.HasPrefix(upper, "RSET"), strings.HasPrefix(upper, "NOOP"):
				_, err = fmt.Fprint(conn, "250 OK\r\n")
			case strings.HasPrefix(upper, "DATA"):
				if _, err = fmt.Fprint(conn, "354 End data with <CR><LF>.<CR><LF>\r\n"); err != nil {
					errs <- err
					return
				}
				var body strings.Builder
				for {
					dataLine, readErr := br.ReadString('\n')
					if readErr != nil {
						errs <- readErr
						return
					}
					if strings.TrimRight(dataLine, "\r\n") == "." {
						break
					}
					body.WriteString(dataLine)
				}
				messages <- body.String()
				_, err = fmt.Fprint(conn, "250 Queued\r\n")
			case strings.HasPrefix(upper, "QUIT"):
				_, _ = fmt.Fprint(conn, "221 Bye\r\n")
				return
			default:
				_, err = fmt.Fprint(conn, "250 OK\r\n")
			}
			if err != nil {
				errs <- err
				return
			}
		}
	}()
	return addr.IP.String(), addr.Port, messages, errs
}

func unusedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestInvitationEmailQueuesForPlatform(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	alice := uuid.MustParse("a1111111-1111-4111-8111-111111111111")

	platform := decodeInto[struct {
		ID uuid.UUID `json:"id"`
	}](t, env.do(http.MethodPost, "/api/v1/platforms", "", map[string]any{
		"code": "notify-invite", "name": "Notice Platform", "owner_user_ids": []string{alice.String()},
	}))

	rec := env.do(http.MethodPost, "/api/v1/invitations", "", map[string]any{
		"email": "invitee@example.edu", "platform_id": platform.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("invitation: %d %s", rec.Code, rec.Body.String())
	}
	got := decodeInto[struct {
		Delivery string `json:"delivery"`
	}](t, rec)
	if got.Delivery != "queued" {
		t.Fatalf("expected queued: %s", rec.Body.String())
	}
	jobs := claimQueuedJobs(t, env, 5)
	if len(jobs) != 1 {
		t.Fatalf("expected one job, got %d", len(jobs))
	}
	// Routing is persisted: the worker resolves the platform's provider (or the
	// global one) from this column.
	if jobs[0].PlatformID == nil || *jobs[0].PlatformID != platform.ID {
		t.Fatalf("job platform = %v, want %s", jobs[0].PlatformID, platform.ID)
	}
	if !strings.Contains(jobs[0].Body, "the invitation is applied automatically") || strings.Contains(jobs[0].Body, "?invitation=") || !strings.Contains(jobs[0].Subject, "Notice Platform") {
		t.Fatalf("unexpected body: %q / %q", jobs[0].Subject, jobs[0].Body)
	}
}

func TestApprovalEmailQueuesGlobally(t *testing.T) {
	env := newEnvWithPolicy(t, devPolicy())
	rec := env.do(http.MethodGet, "/api/v1/me/platforms", "approvee", nil)
	pending := decodeInto[struct {
		User struct {
			ID uuid.UUID `json:"id"`
		} `json:"user"`
	}](t, rec)

	rec = env.do(http.MethodPost, "/api/v1/users/"+pending.User.ID.String()+"/approve", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	if got := decodeInto[struct {
		Delivery string `json:"delivery"`
	}](t, rec); got.Delivery != "queued" {
		t.Fatalf("expected queued approval: %s", rec.Body.String())
	}
	jobs := claimQueuedJobs(t, env, 5)
	if len(jobs) != 1 || jobs[0].To != "approvee@dev.local" || jobs[0].PlatformID != nil {
		t.Fatalf("unexpected global approval job: %+v", jobs)
	}
	if !strings.Contains(jobs[0].Subject, "active") {
		t.Fatalf("unexpected subject: %q", jobs[0].Subject)
	}
}

package profile

import (
	"context"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/store"
)

type fakeStore struct {
	people []store.ManagedIdentity
	logins map[uuid.UUID]string
}

func (f *fakeStore) ListManagedIdentities(_ context.Context, _ string) ([]store.ManagedIdentity, error) {
	return f.people, nil
}

func (f *fakeStore) GitHubLogins(_ context.Context) (map[uuid.UUID]string, error) {
	return f.logins, nil
}

type fakeKC struct {
	mu       sync.Mutex
	profiles map[string]keycloak.Profile
	updates  []keycloak.ProfileUpdate
}

func (f *fakeKC) GetUser(_ context.Context, userID string) (keycloak.Profile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.profiles[userID]
	if !ok {
		return keycloak.Profile{}, keycloak.ErrNotFound
	}
	return p, nil
}

func (f *fakeKC) UpdateUserProfile(_ context.Context, userID string, in keycloak.ProfileUpdate) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.profiles[userID]
	if !ok {
		return keycloak.ErrNotFound
	}
	p.FirstName, p.LastName = in.FirstName, in.LastName
	if e := strings.TrimSpace(in.Email); e != "" {
		p.Email = e
	}
	if p.Attributes == nil {
		p.Attributes = map[string][]string{}
	}
	set := func(key, value string) {
		if strings.TrimSpace(value) == "" {
			delete(p.Attributes, key)
			return
		}
		p.Attributes[key] = []string{value}
	}
	set("chineseName", in.ChineseName)
	set("employeeId", in.EmployeeID)
	f.profiles[userID] = p
	f.updates = append(f.updates, in)
	return nil
}

func (f *fakeKC) SetUserAttribute(_ context.Context, userID, key, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.profiles[userID]
	if !ok {
		return keycloak.ErrNotFound
	}
	if p.Attributes == nil {
		p.Attributes = map[string][]string{}
	}
	if value = strings.TrimSpace(value); value == "" {
		delete(p.Attributes, key)
	} else {
		p.Attributes[key] = []string{value}
	}
	f.profiles[userID] = p
	return nil
}

func (f *fakeKC) updateCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.updates)
}

// scrapeCounter reads a counter from the metrics registry. Counters are
// cumulative, so callers compare the value before and after an action.
func scrapeCounter(t *testing.T, name, labels string) float64 {
	t.Helper()
	rec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != 200 {
		t.Fatalf("metrics scrape: status %d", rec.Code)
	}
	prefix := name + "{" + labels + "}"
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, prefix))
		got, err := strconv.ParseFloat(value, 64)
		if err != nil {
			t.Fatalf("parse %q: %v", line, err)
		}
		return got
	}
	return 0
}

func TestReconcileDetectsThenFixesDrift(t *testing.T) {
	userID := uuid.New()
	subject := "kc-" + userID.String()
	people := []store.ManagedIdentity{{
		UserID: userID, Username: "jiete", DisplayName: "Jiete Xue",
		EmployeeID: "E123", Email: "jiete@example.edu", Subject: subject,
	}}
	fs := &fakeStore{people: people, logins: map[uuid.UUID]string{userID: "jietexue"}}
	kc := &fakeKC{profiles: map[string]keycloak.Profile{
		subject: {
			Username: "jiete", FirstName: "Stale", LastName: "", Email: "jiete@example.edu",
			Attributes: map[string][]string{"githubLogin": {"jietexue"}},
		},
	}}

	ctx := context.Background()
	driftBefore := scrapeCounter(t, "iam_profile_drift_total", `field="first_name"`)

	// Dry run: drift is reported, nothing is written.
	results, fixed, err := Reconcile(ctx, fs, kc, "issuer", true, true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if len(results) != 1 || fixed != 0 {
		t.Fatalf("dry run: results=%+v fixed=%d", results, fixed)
	}
	want := []string{FieldFirstName, FieldLastName, FieldEmployeeID}
	if !reflect.DeepEqual(results[0].Fields, want) {
		t.Fatalf("dry run fields = %v, want %v", results[0].Fields, want)
	}
	if kc.updateCount() != 0 {
		t.Fatalf("dry run must not write, got %d updates", kc.updateCount())
	}
	if got := scrapeCounter(t, "iam_profile_drift_total", `field="first_name"`) - driftBefore; got != 1 {
		t.Fatalf("drift metric delta = %v, want 1", got)
	}

	// Fix run: the profile is rewritten and a second pass finds no drift.
	fixedBefore := scrapeCounter(t, "iam_profile_reconcile_fixed_total", `field="first_name"`)
	results, fixed, err = Reconcile(ctx, fs, kc, "issuer", false, true)
	if err != nil {
		t.Fatalf("fix run: %v", err)
	}
	if len(results) != 1 || fixed != 3 {
		t.Fatalf("fix run: results=%+v fixed=%d", results, fixed)
	}
	if kc.updateCount() != 1 {
		t.Fatalf("fix run should write once, got %d", kc.updateCount())
	}
	if got := scrapeCounter(t, "iam_profile_reconcile_fixed_total", `field="first_name"`) - fixedBefore; got != 1 {
		t.Fatalf("fixed metric delta = %v, want 1", got)
	}

	results, fixed, err = Reconcile(ctx, fs, kc, "issuer", false, true)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if len(results) != 0 || fixed != 0 {
		t.Fatalf("after fix want no drift, got %+v fixed=%d", results, fixed)
	}
}

func TestReconcileFixesEmailAndGitHubDrift(t *testing.T) {
	userID := uuid.New()
	subject := "kc-email-" + userID.String()
	fs := &fakeStore{
		people: []store.ManagedIdentity{{
			UserID: userID, Username: "toby", DisplayName: "Toby Chen",
			EmployeeID: "E9", Email: "toby@example.edu", Subject: subject,
		}},
		logins: map[uuid.UUID]string{userID: "toby-gh"},
	}
	kc := &fakeKC{profiles: map[string]keycloak.Profile{
		subject: {
			Username: "toby", FirstName: "Toby", LastName: "Chen", Email: "old@example.edu",
			Attributes: map[string][]string{"employeeId": {"E9"}, "githubLogin": {"old-gh"}},
		},
	}}

	// Dry run reports the drift and writes nothing.
	results, fixed, err := Reconcile(context.Background(), fs, kc, "issuer", true, true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	want := []string{FieldEmail, FieldGitHubLogin}
	if len(results) != 1 || fixed != 0 || !reflect.DeepEqual(results[0].Fields, want) {
		t.Fatalf("dry run: results=%+v fixed=%d, want %v", results, fixed, want)
	}
	if kc.updateCount() != 0 {
		t.Fatalf("dry run must not write, got %d", kc.updateCount())
	}

	// Fix run repairs the email (profile PUT) and the GitHub login (attribute).
	results, fixed, err = Reconcile(context.Background(), fs, kc, "issuer", false, true)
	if err != nil {
		t.Fatalf("fix run: %v", err)
	}
	if len(results) != 1 || fixed != 2 {
		t.Fatalf("fix run: results=%+v fixed=%d, want both fields fixed", results, fixed)
	}
	if kc.updateCount() != 1 {
		t.Fatalf("fix run should write the profile once, got %d", kc.updateCount())
	}
	if got := kc.profiles[subject].Email; got != "toby@example.edu" {
		t.Fatalf("email = %q, want the IAM value", got)
	}
	if got := kc.profiles[subject].FirstAttribute("githubLogin"); got != "toby-gh" {
		t.Fatalf("githubLogin = %q, want toby-gh", got)
	}

	// Second pass finds nothing to do.
	results, fixed, err = Reconcile(context.Background(), fs, kc, "issuer", false, true)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if len(results) != 0 || fixed != 0 {
		t.Fatalf("after fix want no drift, got %+v fixed=%d", results, fixed)
	}
}

func TestReconcileSkipsUnknownKeycloakUser(t *testing.T) {
	uid := uuid.New()
	fs := &fakeStore{people: []store.ManagedIdentity{{
		UserID: uid, Username: "ghost", DisplayName: "Ghost", Subject: "missing",
	}}}
	results, fixed, err := Reconcile(context.Background(), fs, &fakeKC{profiles: map[string]keycloak.Profile{}}, "issuer", false, false)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if fixed != 0 || len(results) != 1 || results[0].Fields[0] != FieldMissing {
		t.Fatalf("want a missing_in_keycloak result, got %+v fixed=%d", results, fixed)
	}
}

func TestReconcileRequiresKeycloak(t *testing.T) {
	if _, _, err := Reconcile(context.Background(), &fakeStore{}, nil, "issuer", true, true); err == nil {
		t.Fatal("want an error when the admin API is not configured")
	}
}

// A Chinese display name must fill chineseName without wiping the romanized
// first/last name Keycloak already holds (the "Jet must complete profile" bug).
func TestReconcileKeepsRomanizedNameForCJKDisplay(t *testing.T) {
	userID := uuid.New()
	subject := "kc-cjk-" + userID.String()
	fs := &fakeStore{people: []store.ManagedIdentity{{
		UserID: userID, Username: "Jet", DisplayName: "测试用户",
		EmployeeID: "20253121013", Email: "demo-user@example.edu", Subject: subject,
	}}}
	kc := &fakeKC{profiles: map[string]keycloak.Profile{
		subject: {
			Username: "Jet", FirstName: "Jiete", LastName: "XUE",
			Email: "demo-user@example.edu", Attributes: map[string][]string{"employeeId": {"20253121013"}},
		},
	}}

	results, fixed, err := Reconcile(context.Background(), fs, kc, "issuer", false, false)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(results) != 1 || fixed != 1 || !reflect.DeepEqual(results[0].Fields, []string{FieldChineseName}) {
		t.Fatalf("want only chinese_name fixed, got %+v fixed=%d", results, fixed)
	}
	p := kc.profiles[subject]
	if p.FirstName != "Jiete" || p.LastName != "XUE" {
		t.Fatalf("romanized name was clobbered: %q %q", p.FirstName, p.LastName)
	}
	if got := p.FirstAttribute("chineseName"); got != "测试用户" {
		t.Fatalf("chineseName = %q, want Test User", got)
	}
	if p.Email != "demo-user@example.edu" {
		t.Fatalf("email = %q", p.Email)
	}
	if _, fixed, err := Reconcile(context.Background(), fs, kc, "issuer", false, false); err != nil || fixed != 0 {
		t.Fatalf("second pass: fixed=%d err=%v", fixed, err)
	}
}

// Keycloak's synthetic service-account users are not people and must not get
// IAM's placeholder display name projected onto them.
func TestReconcileSkipsServiceAccounts(t *testing.T) {
	uid := uuid.New()
	fs := &fakeStore{people: []store.ManagedIdentity{{
		UserID: uid, Username: "service-account-iam-ops", DisplayName: "service-account-iam-ops",
		Email: "svc@iam.local", Subject: "svc-kc",
	}}}
	kc := &fakeKC{profiles: map[string]keycloak.Profile{
		"svc-kc": {Username: "service-account-iam-ops", ServiceAccountClientID: "iam-ops"},
	}}
	results, fixed, err := Reconcile(context.Background(), fs, kc, "issuer", false, true)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(results) != 0 || fixed != 0 || kc.updateCount() != 0 {
		t.Fatalf("service account must be ignored, got %+v fixed=%d writes=%d", results, fixed, kc.updateCount())
	}
}

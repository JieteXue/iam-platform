package config

import (
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	base := Config{AuthMode: "dev", RegistrationMode: "invite", DatabaseURL: "postgres://localhost/iam",
		EmailWorkerInterval: time.Second, EmailWorkerBatch: 1, EmailMaxAttempts: 1}
	if err := base.Validate(); err != nil {
		t.Fatalf("default-ish config should validate: %v", err)
	}

	cases := []struct {
		name string
		cfg  Config
	}{
		{"bad auth mode", Config{AuthMode: "trust", RegistrationMode: "invite"}},
		{"bad registration", Config{AuthMode: "dev", RegistrationMode: "maybe"}},
		{"oidc without issuer", Config{AuthMode: "oidc", RegistrationMode: "invite"}},
	}
	for _, tc := range cases {
		if err := tc.cfg.Validate(); err == nil {
			t.Fatalf("%s: expected an error", tc.name)
		}
	}
}

func TestBoolEnvDefaults(t *testing.T) {
	t.Setenv("IAM_TEST_BOOL", "")
	if !boolEnv("IAM_TEST_BOOL", true) {
		t.Fatal("empty value should use the default")
	}
	t.Setenv("IAM_TEST_BOOL", "false")
	if boolEnv("IAM_TEST_BOOL", true) {
		t.Fatal("false should be honoured")
	}
	t.Setenv("IAM_TEST_BOOL", "1")
	if !boolEnv("IAM_TEST_BOOL", false) {
		t.Fatal("1 should be true")
	}
}

func TestLoadRegistrationPolicy(t *testing.T) {
	t.Setenv("IAM_REGISTRATION_EMAIL_DOMAINS", "Example.edu, @zju.edu.cn")
	t.Setenv("IAM_REGISTRATION_REQUIRE_EMPLOYEE_ID", "true")
	t.Setenv("PUBLIC_LOGIN_CLIENT_ID", "portal")
	cfg := Load()
	if len(cfg.RegistrationEmailDomains) != 2 || cfg.RegistrationEmailDomains[0] != "example.edu" {
		t.Fatalf("domains not parsed: %#v", cfg.RegistrationEmailDomains)
	}
	if !cfg.RegistrationRequireEmployeeID {
		t.Fatal("employee id requirement not read from env")
	}
	if cfg.PublicLoginClientID != "portal" {
		t.Fatalf("public login client: %q", cfg.PublicLoginClientID)
	}
}

func TestGitHubStarDefaults(t *testing.T) {
	t.Setenv("GITHUB_STAR_ALLOW_ANY", "")
	t.Setenv("GITHUB_STAR_DAILY_CAP", "")
	cfg := Load()
	if !cfg.GitHubStarAllowAny {
		t.Fatal("starring must be open by default (GITHUB_STAR_ALLOW_ANY=true)")
	}
	if cfg.GitHubStarDailyCap != 50 {
		t.Fatalf("daily cap = %d, want 50", cfg.GitHubStarDailyCap)
	}
	t.Setenv("GITHUB_STAR_ALLOW_ANY", "false")
	t.Setenv("GITHUB_STAR_DAILY_CAP", "7")
	cfg = Load()
	if cfg.GitHubStarAllowAny || cfg.GitHubStarDailyCap != 7 {
		t.Fatalf("explicit values ignored: %v %d", cfg.GitHubStarAllowAny, cfg.GitHubStarDailyCap)
	}
}

func TestValidateFailFast(t *testing.T) {
	base := Config{
		DatabaseURL: "postgres://localhost/iam", AuthMode: "dev", RegistrationMode: "invite",
		EmailWorkerInterval: 5 * time.Second, EmailWorkerBatch: 20, EmailMaxAttempts: 5,
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("baseline config rejected: %v", err)
	}
	cases := map[string]func(*Config){
		"no database":    func(c *Config) { c.DatabaseURL = "" },
		"bad auth mode":  func(c *Config) { c.AuthMode = "trust" },
		"no issuer":      func(c *Config) { c.AuthMode = "oidc"; c.OIDCClientID = "x" },
		"relative base":  func(c *Config) { c.PublicBaseURL = "/iam" },
		"zero interval":  func(c *Config) { c.EmailWorkerInterval = 0 },
		"half a github":  func(c *Config) { c.GitHubClientID = "id" },
		"zero attempts":  func(c *Config) { c.EmailMaxAttempts = 0 },
		"zero batch":     func(c *Config) { c.EmailWorkerBatch = -1 },
		"negative cache": func(c *Config) { c.AuthzCacheTTL = -time.Second },
	}
	for name, mutate := range cases {
		cfg := base
		mutate(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	ok := base
	ok.AuthMode = "oidc"
	ok.OIDCIssuer = "https://iam.example.com/auth/realms/main"
	ok.OIDCClientID = "iam-admin-web"
	ok.PublicBaseURL = "https://iam.example.com"
	ok.GitHubClientID, ok.GitHubClientSecret = "id", "secret"
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

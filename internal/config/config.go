// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr        string
	DatabaseURL string
	AuthMode    string
	OIDCIssuer  string
	// OIDCDiscoveryURL lets the server fetch discovery from an internal
	// address (split-horizon) while tokens still carry OIDCIssuer. Empty means
	// "use OIDCIssuer".
	OIDCDiscoveryURL string
	OIDCClientID     string
	OIDCAdminRole    string
	OIDCServiceRole  string
	// OIDCClientPlatforms maps client ids to allowed platforms:
	// "platform-a-api=teaching,platform-b-api=research+project".
	OIDCClientPlatforms string
	CORSOrigins         []string
	// AUTHZ_ENGINE: sql (default), shadow (SQL authoritative + OpenFGA comparison),
	// or openfga (SQL resolves candidates, OpenFGA confirms membership).
	AuthzEngine     string
	OpenFGAAPIURL   string
	OpenFGAStoreID  string
	OpenFGAModelID  string
	RedisURL        string
	AuthzCacheTTL   time.Duration
	OTELEndpoint    string
	OTELServiceName string
	// RegistrationMode controls what happens on the first login of an unknown
	// OIDC identity: "open" (active immediately), "invite" (pending until an
	// administrator approves; invites activate automatically) or "closed"
	// (reject unknown identities).
	RegistrationMode string
	// LinkByVerifiedEmail binds a new OIDC identity to an existing account that
	// has the same verified email address.
	LinkByVerifiedEmail bool
	// LinkByUsername binds by username when no identity or email match exists.
	LinkByUsername bool
	// RegistrationEmailDomains restricts new self-registered accounts to these
	// domains (comma separated, e.g. "example.edu").
	RegistrationEmailDomains []string
	// RegistrationRequireEmployeeID rejects new accounts without an employee id.
	RegistrationRequireEmployeeID bool
	// PublicBaseURL is used to build absolute invitation links in emails.
	PublicBaseURL string
	// PublicLoginClientID is the browser client used in self-registration links.
	PublicLoginClientID string
	// Keycloak Admin API (session visibility / forced logout). Empty URL disables.
	KeycloakAdminURL      string
	KeycloakRealm         string
	KeycloakAdminRealm    string
	KeycloakAdminClientID string
	KeycloakAdminSecret   string
	KeycloakAdminUser     string
	KeycloakAdminPassword string
	// GitHub star credential vault. Empty client id/secret files disable the
	// feature; GITHUB_TOKEN_KEY_FILE must hold a base64 32-byte AES key.
	GitHubClientID         string
	GitHubClientSecret     string
	GitHubClientIDFile     string
	GitHubClientSecretFile string
	GitHubTokenKey         string
	GitHubTokenKeyFile     string
	GitHubCallbackURL      string
	GitHubReturnOrigins    []string
	GitHubStarAllowAny     bool
	// GitHubStarDailyCap bounds star calls per user per day (0 = off).
	GitHubStarDailyCap int
	// StatusProbes lists extra public health endpoints for /public/status,
	// formatted as "name=url,name=url".
	StatusProbes string
	// SMTP settings; empty SMTPAddr means invitations are returned as a link only.
	SMTPAddr     string
	SMTPUser     string
	SMTPPassword string
	// SMTPPasswordFile holds the password (read at startup); it wins over
	// SMTP_PASSWORD so the credential never has to sit in iam.env.
	SMTPPasswordFile string
	SMTPFrom         string
	SMTPTLS          string
	// NotifySecretKeyFile encrypts platform SMTP passwords and queued email
	// bodies (AES-256-GCM, base64 32-byte key).
	NotifySecretKeyFile string
	// Durable email queue worker.
	EmailWorkerInterval time.Duration
	EmailWorkerBatch    int
	EmailMaxAttempts    int
	// EmailMetricsAddr exposes the worker's delivery counters (127.0.0.1 by
	// default: they are scraped locally, never through the public nginx).
	EmailMetricsAddr string
	// Per-recipient email throttle: same kind at most once per interval,
	// identical subject deduped inside the window, and a per-day cap.
	EmailMinInterval  time.Duration
	EmailDedupeWindow time.Duration
	EmailDailyCap     int
	// PublicRateLimitRPM caps anonymous probes of the invitation and join-code
	// endpoints per client IP inside the API process (0 disables); nginx also
	// rate-limits these paths on the public host.
	PublicRateLimitRPM   int
	PublicRateLimitBurst int
}

func Load() Config {
	return Config{
		Addr:             env("ADDR", ":8080"),
		DatabaseURL:      env("DATABASE_URL", "postgres://localhost:5432/iam_dev?sslmode=disable"),
		AuthMode:         strings.ToLower(env("AUTH_MODE", "dev")),
		OIDCIssuer:       env("OIDC_ISSUER", "http://localhost:8081/realms/main"),
		OIDCDiscoveryURL: env("OIDC_DISCOVERY_URL", ""),
		OIDCClientID:     env("OIDC_CLIENT_ID", "iam-service"),
		OIDCAdminRole:    env("OIDC_ADMIN_ROLE", "iam-admin"),
		OIDCServiceRole:  env("OIDC_SERVICE_ROLE", "iam-service"),
		OIDCClientPlatforms: env("OIDC_CLIENT_PLATFORMS",
			"platform-a-api=teaching,platform-b-api=research,platform-c-api=project"),
		CORSOrigins:                   splitCSV(env("CORS_ORIGINS", "http://localhost:5173")),
		AuthzEngine:                   strings.ToLower(env("AUTHZ_ENGINE", "sql")),
		OpenFGAAPIURL:                 env("OPENFGA_API_URL", "http://127.0.0.1:18082"),
		OpenFGAStoreID:                os.Getenv("OPENFGA_STORE_ID"),
		OpenFGAModelID:                os.Getenv("OPENFGA_MODEL_ID"),
		RedisURL:                      os.Getenv("REDIS_URL"),
		AuthzCacheTTL:                 durationEnv("AUTHZ_CACHE_TTL", 30*time.Second),
		OTELEndpoint:                  os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		OTELServiceName:               env("OTEL_SERVICE_NAME", "iam-server"),
		RegistrationMode:              strings.ToLower(env("IAM_REGISTRATION_MODE", "open")),
		RegistrationEmailDomains:      splitCSV(strings.ToLower(env("IAM_REGISTRATION_EMAIL_DOMAINS", ""))),
		RegistrationRequireEmployeeID: boolEnv("IAM_REGISTRATION_REQUIRE_EMPLOYEE_ID", false),
		LinkByVerifiedEmail:           boolEnv("IAM_LINK_BY_EMAIL", true),
		LinkByUsername:                boolEnv("IAM_LINK_BY_USERNAME", false),
		PublicBaseURL:                 strings.TrimRight(env("PUBLIC_BASE_URL", ""), "/"),
		PublicLoginClientID:           env("PUBLIC_LOGIN_CLIENT_ID", "iam-admin-web"),
		GitHubClientID:                env("GITHUB_CLIENT_ID", ""),
		GitHubClientSecret:            env("GITHUB_CLIENT_SECRET", ""),
		GitHubClientIDFile:            env("GITHUB_CLIENT_ID_FILE", "/etc/iam/github-client-id"),
		GitHubClientSecretFile:        env("GITHUB_CLIENT_SECRET_FILE", "/etc/iam/github-client-secret"),
		GitHubTokenKey:                env("GITHUB_TOKEN_KEY", ""),
		GitHubTokenKeyFile:            env("GITHUB_TOKEN_KEY_FILE", "/etc/iam/github-token.key"),
		GitHubCallbackURL:             env("GITHUB_CALLBACK_URL", ""),
		GitHubReturnOrigins:           splitCSV(env("GITHUB_RETURN_ORIGINS", "")),
		GitHubStarAllowAny:            strings.EqualFold(env("GITHUB_STAR_ALLOW_ANY", "true"), "true"),
		GitHubStarDailyCap:            intEnv("GITHUB_STAR_DAILY_CAP", 50),
		StatusProbes:                  env("STATUS_PROBES", ""),
		SMTPAddr:                      os.Getenv("SMTP_ADDR"),
		SMTPUser:                      os.Getenv("SMTP_USER"),
		SMTPPassword:                  os.Getenv("SMTP_PASSWORD"),
		SMTPPasswordFile:              env("SMTP_PASSWORD_FILE", ""),
		NotifySecretKeyFile:           env("NOTIFY_SECRET_KEY_FILE", "/etc/iam/notify-token.key"),
		EmailWorkerInterval:           durationEnv("EMAIL_WORKER_INTERVAL", 5*time.Second),
		EmailWorkerBatch:              intEnv("EMAIL_WORKER_BATCH", 20),
		EmailMaxAttempts:              intEnv("EMAIL_MAX_ATTEMPTS", 5),
		EmailMetricsAddr:              env("EMAIL_METRICS_ADDR", "127.0.0.1:18084"),
		SMTPFrom:                      env("SMTP_FROM", "IAM <no-reply@localhost>"),
		SMTPTLS:                       env("SMTP_TLS", "starttls"),
		EmailMinInterval:              durationEnv("EMAIL_MIN_INTERVAL", 60*time.Second),
		EmailDedupeWindow:             durationEnv("EMAIL_DEDUPE_WINDOW", time.Hour),
		EmailDailyCap:                 intEnv("EMAIL_DAILY_CAP", 20),
		PublicRateLimitRPM:            intEnv("PUBLIC_RATE_LIMIT_RPM", 60),
		PublicRateLimitBurst:          intEnv("PUBLIC_RATE_LIMIT_BURST", 20),
		KeycloakAdminURL:              os.Getenv("KEYCLOAK_ADMIN_URL"),
		KeycloakRealm:                 env("KEYCLOAK_REALM", "main"),
		KeycloakAdminRealm:            env("KEYCLOAK_ADMIN_REALM", "master"),
		KeycloakAdminClientID:         os.Getenv("KEYCLOAK_ADMIN_CLIENT_ID"),
		KeycloakAdminSecret:           os.Getenv("KEYCLOAK_ADMIN_CLIENT_SECRET"),
		KeycloakAdminUser:             os.Getenv("KEYCLOAK_ADMIN_USER"),
		KeycloakAdminPassword:         os.Getenv("KEYCLOAK_ADMIN_PASSWORD"),
	}
}

// Validate rejects obviously wrong combinations early (fail fast at startup).
func (c Config) Validate() error {
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	switch c.RegistrationMode {
	case "open", "invite", "closed":
	default:
		return fmt.Errorf("IAM_REGISTRATION_MODE must be open, invite or closed, got %q", c.RegistrationMode)
	}
	switch c.AuthMode {
	case "dev", "oidc":
	default:
		return fmt.Errorf("AUTH_MODE must be dev or oidc, got %q", c.AuthMode)
	}
	if c.AuthMode == "oidc" {
		if strings.TrimSpace(c.OIDCIssuer) == "" {
			return fmt.Errorf("OIDC_ISSUER is required in oidc mode")
		}
		if strings.TrimSpace(c.OIDCClientID) == "" {
			return fmt.Errorf("OIDC_CLIENT_ID is required in oidc mode")
		}
	}
	if c.AuthzCacheTTL < 0 {
		return fmt.Errorf("AUTHZ_CACHE_TTL must not be negative")
	}
	if v := strings.TrimSpace(c.PublicBaseURL); v != "" {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("PUBLIC_BASE_URL must be an absolute http(s) URL, got %q", v)
		}
	}
	if c.EmailWorkerInterval <= 0 {
		return fmt.Errorf("EMAIL_WORKER_INTERVAL must be positive")
	}
	if c.EmailWorkerBatch <= 0 {
		return fmt.Errorf("EMAIL_WORKER_BATCH must be positive")
	}
	if c.EmailMaxAttempts <= 0 {
		return fmt.Errorf("EMAIL_MAX_ATTEMPTS must be positive")
	}
	if (c.GitHubClientID == "") != (c.GitHubClientSecret == "") {
		return fmt.Errorf("GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET must be set together")
	}
	return nil
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func boolEnv(key string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

func intEnv(key string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || v < 0 {
		return def
	}
	return v
}

func durationEnv(key string, def time.Duration) time.Duration {
	v, err := time.ParseDuration(os.Getenv(key))
	if err != nil || v <= 0 {
		return def
	}
	return v
}

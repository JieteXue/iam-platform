package app

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/api"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/cache"
	"github.com/JieteXue/iam-platform/internal/config"
	gh "github.com/JieteXue/iam-platform/internal/github"
	"github.com/JieteXue/iam-platform/internal/notify"
	"github.com/JieteXue/iam-platform/internal/openfga"
	"github.com/JieteXue/iam-platform/internal/secretbox"
	"github.com/JieteXue/iam-platform/internal/store"
	"github.com/JieteXue/iam-platform/internal/telemetry"
)

// RunServer runs the HTTP API until ctx is cancelled or the listener fails.
func RunServer(ctx context.Context) error {
	cfg := config.Load()

	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("config: %w", err)
	}

	rt, err := load(ctx, cfg)
	if err != nil {
		return err
	}
	defer rt.Store.Close()
	st := rt.Store

	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}

	if strings.EqualFold(os.Getenv("SEED_DEMO"), "true") {
		body, err := database.Seed.ReadFile("seed/0001_demo.sql")
		if err != nil {
			return fmt.Errorf("read demo seed: %w", err)
		}
		if err := st.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("seed demo data: %w", err)
		}
		log.Printf("demo data loaded")
	}

	auth, err := authn.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("init auth: %w", err)
	}

	shutdownTelemetry, err := telemetry.Setup(ctx, cfg.OTELServiceName, cfg.OTELEndpoint)
	if err != nil {
		log.Printf("telemetry disabled: %v", err)
	} else {
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = shutdownTelemetry(shutdownCtx)
		}()
		if cfg.OTELEndpoint != "" {
			log.Printf("OpenTelemetry OTLP endpoint: %s", cfg.OTELEndpoint)
		}
	}

	var fga *openfga.Client
	if cfg.AuthzEngine != "sql" {
		if cfg.OpenFGAStoreID == "" || cfg.OpenFGAModelID == "" || rt.OpenFGA == nil {
			return fmt.Errorf("AUTHZ_ENGINE=%s requires OPENFGA_STORE_ID and OPENFGA_MODEL_ID", cfg.AuthzEngine)
		}
		fga = rt.OpenFGA
		log.Printf("authorization engine: %s (openfga=%s store=%s)", cfg.AuthzEngine, cfg.OpenFGAAPIURL, cfg.OpenFGAStoreID)
	}

	var authorizationCache cache.Store
	var rateLimitCounter cache.Counter
	if cfg.RedisURL != "" {
		redisCache, err := cache.NewRedis(cfg.RedisURL)
		if err != nil {
			log.Printf("redis cache disabled: %v", err)
		} else {
			authorizationCache = redisCache
			rateLimitCounter = redisCache
			defer redisCache.Close()
			log.Printf("authorization cache: redis %s ttl=%s", cfg.RedisURL, cfg.AuthzCacheTTL)
		}
	}

	log.Printf("registration policy: mode=%s domains=%v require_employee_id=%v public_base_url=%q",
		cfg.RegistrationMode, cfg.RegistrationEmailDomains, cfg.RegistrationRequireEmployeeID, cfg.PublicBaseURL)

	if cfg.GitHubCallbackURL == "" && cfg.PublicBaseURL != "" {
		cfg.GitHubCallbackURL = strings.TrimRight(cfg.PublicBaseURL, "/") + "/api/v1/github/callback"
	}
	githubClient, githubKey := githubFromConfig(cfg)
	if githubClient != nil {
		log.Printf("github credential vault: enabled (callback %s)", cfg.GitHubCallbackURL)
	}

	if rt.Keycloak != nil {
		log.Printf("keycloak admin enabled for realm %s", cfg.KeycloakRealm)
	}

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: api.NewWithOptions(st, auth, api.Options{
			Origins: cfg.CORSOrigins, AuthzEngine: cfg.AuthzEngine, OpenFGA: fga,
			Cache: authorizationCache, CacheTTL: cfg.AuthzCacheTTL,
			Keycloak:             rt.Keycloak,
			OIDCIssuer:           cfg.OIDCIssuer,
			OIDCAdminRole:        cfg.OIDCAdminRole,
			PublicLoginClientID:  cfg.PublicLoginClientID,
			GitHub:               githubClient,
			GitHubTokenKey:       githubKey,
			GitHubCallbackURL:    cfg.GitHubCallbackURL,
			GitHubReturnOrigins:  cfg.GitHubReturnOrigins,
			GitHubStarAllowAny:   cfg.GitHubStarAllowAny,
			GitHubStarDailyCap:   cfg.GitHubStarDailyCap,
			StatusProbes:         cfg.StatusProbes,
			EmailMinInterval:     cfg.EmailMinInterval,
			EmailDedupeWindow:    cfg.EmailDedupeWindow,
			EmailDailyCap:        cfg.EmailDailyCap,
			PublicRateLimitRPM:   cfg.PublicRateLimitRPM,
			PublicRateLimitBurst: cfg.PublicRateLimitBurst,
			RateLimitCounter:     rateLimitCounter,
			Notifier:             notifierFrom(cfg),
			PublicBaseURL:        cfg.PublicBaseURL,
			Registration: store.ProvisionPolicy{
				Mode:                cfg.RegistrationMode,
				LinkByVerifiedEmail: cfg.LinkByVerifiedEmail,
				LinkByUsername:      cfg.LinkByUsername,
				AllowedEmailDomains: cfg.RegistrationEmailDomains,
				RequireEmployeeID:   cfg.RegistrationRequireEmployeeID,
			},
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("iam-server listening on %s (auth mode: %s)", cfg.Addr, cfg.AuthMode)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		log.Printf("shutting down")
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("server error: %w", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
	return nil
}

// notifierFrom picks SMTP when configured, otherwise a logging no-op.
func notifierFrom(cfg config.Config) notify.Sender {
	if cfg.SMTPAddr == "" {
		return notify.Noop{}
	}
	password := cfg.SMTPPassword
	if cfg.SMTPPasswordFile != "" {
		if b, err := os.ReadFile(cfg.SMTPPasswordFile); err == nil {
			password = strings.TrimSpace(string(b))
		} else {
			log.Printf("smtp: cannot read %s: %v", cfg.SMTPPasswordFile, err)
		}
	}
	return notify.NewSMTP(cfg.SMTPAddr, cfg.SMTPUser, password, cfg.SMTPFrom, cfg.SMTPTLS)
}

// EmailSenderFor resolves the SMTP sender for a queued email: a platform (or
// global) notify provider first, then the environment SMTP. The email worker
// calls it per job; throttling already happened at enqueue time.
func EmailSenderFor(ctx context.Context, st *store.Store, cfg config.Config, platformID *uuid.UUID) notify.Sender {
	if p, err := st.ResolveNotifyProvider(ctx, platformID); err == nil && p != nil {
		smtp := notify.NewSMTP(store.NotifyProviderSMTPAddr(*p), p.Config.Username, p.Config.Password, p.Config.From, p.Config.TLS)
		smtp.Timeout = 10 * time.Second
		return smtp
	}
	return notifierFrom(cfg)
}

func githubFromConfig(cfg config.Config) (*gh.Client, *secretbox.Key) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	id := cfg.GitHubClientID
	secret := cfg.GitHubClientSecret
	if id == "" {
		id = read(cfg.GitHubClientIDFile)
	}
	if secret == "" {
		secret = read(cfg.GitHubClientSecretFile)
	}
	if id == "" || secret == "" {
		return nil, nil
	}
	var key *secretbox.Key
	var err error
	if cfg.GitHubTokenKey != "" {
		raw, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(cfg.GitHubTokenKey))
		if derr != nil {
			log.Printf("github credential vault disabled: GITHUB_TOKEN_KEY is not base64: %v", derr)
			return nil, nil
		}
		key, err = secretbox.New(raw)
	} else {
		key, err = secretbox.LoadKeyFile(cfg.GitHubTokenKeyFile)
	}
	if err != nil {
		log.Printf("github credential vault disabled: token key: %v", err)
		return nil, nil
	}
	return gh.New(id, secret), key
}

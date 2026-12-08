// Package app assembles the long-running processes IAM ships (HTTP server,
// outbox projector, webhook worker) and the one-shot maintenance commands from
// configuration. Command binaries stay thin: they parse flags and call a Run*
// function here.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/openfga"
	"github.com/JieteXue/iam-platform/internal/secretbox"
	"github.com/JieteXue/iam-platform/internal/store"
)

// Runtime bundles the process-wide dependencies shared by the commands.
type Runtime struct {
	Config   config.Config
	Store    *store.Store
	Keycloak *keycloak.Admin
	OpenFGA  *openfga.Client
}

// Load reads the environment configuration and opens the dependencies it
// configures. Keycloak and OpenFGA are optional: when their settings are
// absent the fields stay nil instead of failing, so commands that do not need
// them keep working.
func Load(ctx context.Context) (*Runtime, error) {
	return load(ctx, config.Load())
}

// load opens the runtime for an already-parsed configuration. Callers that
// must validate the configuration before touching the database (the HTTP
// server) use this directly.
func load(ctx context.Context, cfg config.Config) (*Runtime, error) {
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// Notification secrets (platform SMTP passwords, queued email bodies).
	// A missing key keeps the legacy plaintext behaviour rather than failing
	// the whole service (local dev, tests).
	if key, kerr := secretbox.LoadKeyFile(cfg.NotifySecretKeyFile); kerr == nil {
		st.SetNotifySecretKey(key)
	} else if !errors.Is(kerr, fs.ErrNotExist) {
		log.Printf("notify secret key disabled: %v", kerr)
	}
	rt := &Runtime{Config: cfg, Store: st}
	if cfg.KeycloakAdminURL != "" {
		admin, err := keycloak.New(keycloak.Config{
			BaseURL:      cfg.KeycloakAdminURL,
			Realm:        cfg.KeycloakRealm,
			AdminRealm:   cfg.KeycloakAdminRealm,
			ClientID:     cfg.KeycloakAdminClientID,
			ClientSecret: cfg.KeycloakAdminSecret,
			Username:     cfg.KeycloakAdminUser,
			Password:     cfg.KeycloakAdminPassword,
		})
		if err != nil {
			st.Close()
			return nil, fmt.Errorf("keycloak admin: %w", err)
		}
		rt.Keycloak = admin
	}
	if cfg.OpenFGAStoreID != "" && cfg.OpenFGAModelID != "" {
		rt.OpenFGA = openfga.New(cfg.OpenFGAAPIURL, cfg.OpenFGAStoreID, cfg.OpenFGAModelID, nil)
	}
	return rt, nil
}

// WithSignals returns a context that is cancelled on SIGINT/SIGTERM together
// with the function that releases the signal handler.
func WithSignals(ctx context.Context) (context.Context, func()) {
	return signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
}

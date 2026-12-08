// Command iam-profile-reconcile compares every managed identity's IAM record
// with its Keycloak profile and repairs the drift. Run without -fix to print a
// dry-run table; the systemd timer runs it with -fix every 15 minutes.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/profile"
	"github.com/JieteXue/iam-platform/internal/store"
)

func main() {
	fix := flag.Bool("fix", false, "write the expected values to Keycloak (default: dry-run)")
	includeGitHub := flag.Bool("include-github", true, "also reconcile the githubLogin attribute")
	issuer := flag.String("issuer", strings.TrimSpace(os.Getenv("OIDC_ISSUER")), "OIDC issuer of the managed identities")
	flag.Parse()

	if *issuer == "" {
		log.Fatal("issuer is required: pass -issuer or set OIDC_ISSUER")
	}
	if err := run(*fix, *includeGitHub, *issuer); err != nil {
		log.Fatal(err)
	}
}

func run(fix, includeGitHub bool, issuer string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	cfg := config.Load()
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer st.Close()

	kc, err := keycloak.New(keycloak.Config{
		BaseURL:      cfg.KeycloakAdminURL,
		Realm:        cfg.KeycloakRealm,
		AdminRealm:   cfg.KeycloakAdminRealm,
		ClientID:     cfg.KeycloakAdminClientID,
		ClientSecret: cfg.KeycloakAdminSecret,
		Username:     cfg.KeycloakAdminUser,
		Password:     cfg.KeycloakAdminPassword,
	})
	if err != nil {
		return fmt.Errorf("keycloak admin: %w", err)
	}
	if kc == nil {
		return fmt.Errorf("keycloak admin API is not configured (KEYCLOAK_ADMIN_URL is empty)")
	}

	results, fixed, err := profile.Reconcile(ctx, st, kc, issuer, !fix, includeGitHub)
	printTable(results, fixed, fix)
	if err != nil {
		return err
	}
	if fix {
		fmt.Printf("%d accounts drifted, %d fields repaired\n", len(results), fixed)
		return nil
	}
	fmt.Printf("%d accounts drifted (dry-run; pass -fix to repair)\n", len(results))
	return nil
}

func printTable(results []profile.Result, fixed int, fix bool) {
	if len(results) == 0 {
		return
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "SUBJECT\tUSERNAME\tDRIFTED FIELDS")
	for _, r := range results {
		fmt.Fprintf(w, "%s\t%s\t%s\n", r.Subject, r.Username, strings.Join(r.Fields, ","))
	}
	_ = w.Flush()
}

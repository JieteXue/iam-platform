package app

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/JieteXue/iam-platform/internal/attributes"
)

// RunAttrSync rewrites the platform clients' attribute mappers so the Keycloak
// side matches the catalog and the platforms' declared attributes. It is
// idempotent and safe to run on every deploy.
func RunAttrSync(ctx context.Context, dryRun bool) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	rt, err := Load(ctx)
	if err != nil {
		return err
	}
	defer rt.Store.Close()
	if rt.Config.KeycloakAdminURL == "" {
		return fmt.Errorf("KEYCLOAK_ADMIN_URL is not set")
	}
	if rt.Keycloak == nil {
		return fmt.Errorf("keycloak admin is not configured")
	}
	admin := rt.Keycloak
	st := rt.Store

	platforms, err := st.ListPlatforms(ctx)
	if err != nil {
		return fmt.Errorf("list platforms: %w", err)
	}
	for _, p := range platforms {
		clientID := p.Code + "-web"
		if p.RequestedAttributes == nil {
			// Legacy: only keep the additive GitHub claim.
			if dryRun {
				log.Printf("%s: legacy -> ensure githubLogin", clientID)
				continue
			}
			if err := admin.SyncProfileMappers(ctx, clientID, []string{"github_login"}, false); err != nil {
				log.Printf("%s: %v", clientID, err)
				continue
			}
			continue
		}
		if err := attributes.Validate(p.RequestedAttributes); err != nil {
			log.Printf("%s: invalid attributes (%v); skipping", clientID, err)
			continue
		}
		if dryRun {
			log.Printf("%s: %v -> claims %v", clientID, p.RequestedAttributes, attributes.Claims(p.RequestedAttributes))
			continue
		}
		if err := admin.SyncProfileMappers(ctx, clientID, p.RequestedAttributes, true); err != nil {
			log.Printf("%s: %v", clientID, err)
			continue
		}
		log.Printf("%s: synced %d attributes", clientID, len(p.RequestedAttributes))
	}
	return nil
}

package api

import (
	"context"
	"time"

	"github.com/JieteXue/iam-platform/internal/cache"
	"github.com/JieteXue/iam-platform/internal/keycloak"
)

// patAdminTTL is how long a "this PAT owner is a global admin" answer is
// trusted before Keycloak is asked again. Short enough that revoking the role
// takes effect quickly, long enough not to hit Keycloak on every CLI call.
const patAdminTTL = 60 * time.Second

// patIsAdmin reports whether the Keycloak subject holds the admin realm role.
// The answer is cached (shared across replicas when Redis is configured) and
// fails closed: any Keycloak error means "not an admin", so a PAT never gains
// admin rights because the identity provider is unreachable.
func patIsAdmin(ctx context.Context, store cache.Store, enabled bool, ttl time.Duration, kc *keycloak.Admin, subject, role string) bool {
	key := "pat-admin:" + subject + ":" + role
	if enabled && store != nil {
		if raw, ok, err := store.Get(ctx, key); err == nil && ok {
			return len(raw) == 1 && raw[0] == '1'
		}
	}
	ok, err := kc.HasRealmRole(ctx, subject, role)
	if err != nil {
		return false
	}
	if enabled && store != nil {
		_ = store.Set(ctx, key, []byte{boolByte(ok)}, patAdminTTL)
	}
	return ok
}

func boolByte(v bool) byte {
	if v {
		return '1'
	}
	return '0'
}

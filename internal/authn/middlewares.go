package authn

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

func (a *Authenticator) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.mode == "dev" {
			// X-IAM-Dev-User simulates a signed-in non-admin: the admin surface
			// must reject it so permission boundaries can be tested locally.
			if strings.TrimSpace(r.Header.Get("X-IAM-Dev-User")) != "" {
				forbidden(w, "missing admin role")
				return
			}
			actor := r.Header.Get("X-IAM-Actor")
			if actor == "" {
				actor = "dev-admin"
			}
			ctx := context.WithValue(r.Context(), actorKey, actor)
			ctx = context.WithValue(ctx, identityKey, Identity{Username: actor, GlobalAdmin: true})
			ctx = context.WithValue(ctx, accessKey, access{all: true})
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if id, isPAT, ok := a.patIdentity(r); isPAT {
			if !ok {
				unauthorized(w, fmt.Errorf("unknown or revoked personal access token"))
				return
			}
			// A personal token may reach the global admin surface only when its
			// owner is a global administrator and the token is not platform-scoped
			// (the resolver enforces both). Fine-grained scopes are checked later
			// by the API's requireTokenScope middleware.
			if !id.GlobalAdmin {
				forbidden(w, "global administrator required")
				return
			}
			ctx := context.WithValue(r.Context(), actorKey, id.Username)
			ctx = context.WithValue(ctx, identityKey, id)
			ctx = context.WithValue(ctx, accessKey, access{all: true})
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		c, raw, err := a.verify(r)
		if err != nil {
			unauthorized(w, err)
			return
		}
		if !hasRole(c, a.adminRole) {
			forbidden(w, "missing admin role")
			return
		}
		ctx := context.WithValue(r.Context(), actorKey, actorOf(c, raw))
		ctx = context.WithValue(ctx, identityKey, Identity{
			Username: actorOf(c, raw), Email: c.Email, EmailVerified: c.EmailVerified,
			Subject: c.Subject, Issuer: c.Issuer, GlobalAdmin: true, Azp: c.Azp,
		})
		ctx = context.WithValue(ctx, accessKey, access{all: true})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireService allows service clients and admins (so the console can preview checks).
func (a *Authenticator) RequireService(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.mode == "dev" {
			actor := r.Header.Get("X-IAM-Actor")
			if actor == "" {
				actor = "dev-service"
			}
			ctx := context.WithValue(r.Context(), actorKey, actor)
			ctx = context.WithValue(ctx, identityKey, Identity{Username: actor, GlobalAdmin: true})
			ctx = context.WithValue(ctx, accessKey, access{all: true})
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if _, isPAT, _ := a.patIdentity(r); isPAT {
			forbidden(w, "personal access tokens cannot query authorization; use the platform machine client")
			return
		}
		c, raw, err := a.verify(r)
		if err != nil {
			unauthorized(w, err)
			return
		}
		acc := access{platforms: map[string]bool{}}
		switch {
		case hasRole(c, a.adminRole), hasRole(c, a.serviceRole), c.Azp == a.clientID:
			// The IAM service itself and admins are trusted across platforms.
			acc.all = true
		default:
			acc.platforms = a.clientPlatforms[c.Azp]
			if len(acc.platforms) == 0 {
				forbidden(w, "client is not allowed to query authorization")
				return
			}
		}
		ctx := context.WithValue(r.Context(), actorKey, actorOf(c, raw))
		ctx = context.WithValue(ctx, identityKey, Identity{
			Username: actorOf(c, raw), Email: c.Email, EmailVerified: c.EmailVerified,
			Subject: c.Subject, Issuer: c.Issuer, GlobalAdmin: hasRole(c, a.adminRole), Azp: c.Azp,
		})
		ctx = context.WithValue(ctx, accessKey, acc)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireAuthenticated only verifies the token (or dev mode). Platform-scoped
// authorization is performed by the API using the IAM super-admin binding.
func (a *Authenticator) RequireAuthenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.mode == "dev" {
			// Dev mode trusts the caller. Setting X-IAM-Dev-User simulates a
			// non-admin identity (an IAM username) so platform-scoped
			// authorization can be exercised locally.
			actor := strings.TrimSpace(r.Header.Get("X-IAM-Dev-User"))
			identity := Identity{Username: "dev-admin", Issuer: "dev", Subject: "dev:dev-admin", GlobalAdmin: true}
			if actor != "" {
				identity = Identity{
					Username: actor, Issuer: "dev", Subject: "dev:" + actor,
					Email: actor + "@dev.local", EmailVerified: true, GlobalAdmin: false,
				}
			}
			ctx := context.WithValue(r.Context(), actorKey, identity.Username)
			ctx = context.WithValue(ctx, identityKey, identity)
			ctx = context.WithValue(ctx, accessKey, access{all: identity.GlobalAdmin})
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if id, isPAT, ok := a.patIdentity(r); isPAT {
			if !ok {
				unauthorized(w, fmt.Errorf("unknown or revoked personal access token"))
				return
			}
			ctx := context.WithValue(r.Context(), actorKey, id.Username)
			ctx = context.WithValue(ctx, identityKey, id)
			ctx = context.WithValue(ctx, accessKey, access{all: false})
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		c, raw, err := a.verify(r)
		if err != nil {
			unauthorized(w, err)
			return
		}
		ctx := context.WithValue(r.Context(), actorKey, actorOf(c, raw))
		ctx = context.WithValue(ctx, identityKey, Identity{
			Username:       actorOf(c, raw),
			Email:          c.Email,
			EmailVerified:  c.EmailVerified,
			Subject:        c.Subject,
			Issuer:         c.Issuer,
			GlobalAdmin:    hasRole(c, a.adminRole),
			DisplayName:    c.displayName(),
			ChineseName:    firstNonEmpty(c.ChineseName, c.ChineseNameAlt),
			EmployeeID:     firstNonEmpty(c.EmployeeID, c.EmployeeIDAlt),
			Name:           c.fullName(),
			ServiceAccount: c.serviceAccount(),
			SessionID:      c.Sid,
			Azp:            c.Azp,
		})
		ctx = context.WithValue(ctx, accessKey, access{all: hasRole(c, a.adminRole)})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func unauthorized(w http.ResponseWriter, err error) {
	writeAuthError(w, http.StatusUnauthorized, "unauthorized", err.Error())
}

func forbidden(w http.ResponseWriter, msg string) {
	writeAuthError(w, http.StatusForbidden, "forbidden", msg)
}

func writeAuthError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"code": code, "message": msg},
	})
}

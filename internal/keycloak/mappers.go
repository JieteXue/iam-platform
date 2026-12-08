package keycloak

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/JieteXue/iam-platform/internal/attributes"
)

// MapperPrefix marks the protocol mappers this service owns on a platform
// client. Anything else on the client is left alone.
const MapperPrefix = "iam-attr-"

// propertyFor maps a claim to the Keycloak user property that feeds it.
// Attributes (custom fields) are handled separately.
var propertyFor = map[string]struct {
	Property string
	Boolean  bool
}{
	"preferred_username": {"username", false},
	"email":              {"email", false},
	"email_verified":     {"emailVerified", true},
	"given_name":         {"firstName", false},
	"family_name":        {"lastName", false},
}

type mapperModel struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	ProtocolMapper string         `json:"protocolMapper"`
	Config         map[string]any `json:"config"`
}

// SyncProfileMappers rewrites the attribute mappers on a platform client so the
// token and userinfo only contain the granted attributes. When trimScopes is
// true the client stops advertising the profile/email scopes (declared mode);
// legacy clients keep their scopes and only get extra claims added.
func (a *Admin) SyncProfileMappers(ctx context.Context, clientID string, keys []string, trimScopes bool) error {
	if a == nil {
		return nil
	}
	id, found, err := a.findClientID(ctx, clientID)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	base := "/admin/realms/" + url.PathEscape(a.cfg.Realm) + "/clients/" + url.PathEscape(id)

	var existing []mapperModel
	if err := a.do(ctx, http.MethodGet, base+"/protocol-mappers/models", &existing); err != nil {
		return err
	}
	for _, m := range existing {
		if !strings.HasPrefix(m.Name, MapperPrefix) {
			continue
		}
		if err := a.do(ctx, http.MethodDelete, base+"/protocol-mappers/models/"+url.PathEscape(m.ID), nil); err != nil {
			return fmt.Errorf("delete mapper %s: %w", m.Name, err)
		}
	}
	for _, key := range attributes.Expand(keys) {
		attr, ok := attributes.Lookup(key)
		if !ok || attr.Claim == "" {
			continue
		}
		model := mapperFor(attr)
		if model == nil {
			continue
		}
		if err := a.doJSON(ctx, http.MethodPost, base+"/protocol-mappers/models", model, nil); err != nil {
			return fmt.Errorf("create mapper %s: %w", attr.Claim, err)
		}
	}
	if trimScopes {
		for _, name := range []string{"profile", "email"} {
			if err := a.removeClientScope(ctx, id, "default-client-scopes", name); err != nil {
				return err
			}
			if err := a.removeClientScope(ctx, id, "optional-client-scopes", name); err != nil {
				return err
			}
		}
	}
	return nil
}

func mapperFor(attr attributes.Attribute) map[string]any {
	config := map[string]any{
		"claim.name":                attr.Claim,
		"jsonType.label":            "String",
		"id.token.claim":            true,
		"access.token.claim":        true,
		"userinfo.token.claim":      true,
		"introspection.token.claim": true,
	}
	name := MapperPrefix + attr.Claim
	if attr.Claim == "name" {
		// Keycloak has no "name" user property; the full-name mapper builds it
		// from firstName + lastName. IAM's own display_name stays authoritative
		// in /api/v1/me/profile.
		return map[string]any{
			"name": name, "protocol": "openid-connect",
			"protocolMapper": "oidc-full-name-mapper",
			"config":         config,
		}
	}
	if p, ok := propertyFor[attr.Claim]; ok {
		config["user.attribute"] = p.Property
		if p.Boolean {
			config["jsonType.label"] = "boolean"
		}
		return map[string]any{
			"name": name, "protocol": "openid-connect",
			"protocolMapper": "oidc-usermodel-property-mapper",
			"config":         config,
		}
	}
	// Custom user attribute (chineseName, employeeId, githubLogin).
	config["user.attribute"] = attr.Claim
	return map[string]any{
		"name": name, "protocol": "openid-connect",
		"protocolMapper": "oidc-usermodel-attribute-mapper",
		"config":         config,
	}
}

func (a *Admin) removeClientScope(ctx context.Context, clientID, kind, scopeName string) error {
	path := "/admin/realms/" + url.PathEscape(a.cfg.Realm) + "/clients/" + url.PathEscape(clientID) + "/" + kind
	var scopes []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := a.do(ctx, http.MethodGet, path, &scopes); err != nil {
		return err
	}
	for _, s := range scopes {
		if s.Name != scopeName {
			continue
		}
		if err := a.do(ctx, http.MethodDelete, path+"/"+url.PathEscape(s.ID), nil); err != nil {
			return fmt.Errorf("remove scope %s: %w", scopeName, err)
		}
	}
	return nil
}

// SetUserAttribute writes one custom attribute on a Keycloak user, preserving
// the others. An empty value deletes it.
func (a *Admin) SetUserAttribute(ctx context.Context, userID, key, value string) error {
	if a == nil {
		return nil
	}
	cur, err := a.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	attrs := map[string][]string{}
	for k, values := range cur.Attributes {
		attrs[k] = values
	}
	if value = strings.TrimSpace(value); value == "" {
		delete(attrs, key)
	} else {
		attrs[key] = []string{value}
	}
	body := map[string]any{
		"id": cur.ID, "username": cur.Username, "email": cur.Email,
		"emailVerified": cur.EmailVerified, "enabled": true,
		"firstName": cur.FirstName, "lastName": cur.LastName,
		"attributes": attrs,
	}
	path := fmt.Sprintf("/admin/realms/%s/users/%s", url.PathEscape(a.cfg.Realm), url.PathEscape(userID))
	return a.doJSON(ctx, http.MethodPut, path, body, nil)
}

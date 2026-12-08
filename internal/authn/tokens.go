package authn

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/JieteXue/iam-platform/internal/config"
)

type Authenticator struct {
	patResolver     TokenResolver
	mode            string
	adminRole       string
	serviceRole     string
	clientID        string
	verifier        *oidc.IDTokenVerifier
	clientPlatforms map[string]map[string]bool
}

func New(ctx context.Context, cfg config.Config) (*Authenticator, error) {
	a := &Authenticator{
		mode:            cfg.AuthMode,
		adminRole:       cfg.OIDCAdminRole,
		serviceRole:     cfg.OIDCServiceRole,
		clientID:        cfg.OIDCClientID,
		clientPlatforms: parseClientPlatforms(cfg.OIDCClientPlatforms),
	}
	if a.mode == "dev" {
		return a, nil
	}
	if a.mode != "oidc" {
		return nil, fmt.Errorf("unsupported AUTH_MODE %q", a.mode)
	}
	issuer := strings.TrimSpace(cfg.OIDCIssuer)
	discovery := strings.TrimSpace(cfg.OIDCDiscoveryURL)
	if discovery == "" || discovery == issuer {
		provider, err := oidc.NewProvider(ctx, issuer)
		if err != nil {
			return nil, fmt.Errorf("discover OIDC provider: %w", err)
		}
		a.verifier = provider.Verifier(&oidc.Config{SkipClientIDCheck: true})
		return a, nil
	}
	// Split horizon: fetch the document from the internal address but verify
	// tokens against the public issuer they carry.
	doc, err := fetchDiscovery(ctx, discovery)
	if err != nil {
		return nil, fmt.Errorf("discover OIDC provider: %w", err)
	}
	keySet := oidc.NewRemoteKeySet(ctx, doc.JWKSURI)
	a.verifier = oidc.NewVerifier(issuer, keySet, &oidc.Config{SkipClientIDCheck: true})
	return a, nil
}

// SetTokenResolver enables personal access tokens (see store.APITokenPrefix).
func (a *Authenticator) SetTokenResolver(fn TokenResolver) { a.patResolver = fn }

// patIdentity resolves a personal access token, if the request carries one.
func (a *Authenticator) patIdentity(r *http.Request) (Identity, bool, bool) {
	if a.patResolver == nil {
		return Identity{}, false, false
	}
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return Identity{}, false, false
	}
	raw := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	if !strings.HasPrefix(raw, APITokenPrefix) {
		return Identity{}, false, false
	}
	id, ok := a.patResolver(r.Context(), raw)
	return id, true, ok
}
func (a *Authenticator) verify(r *http.Request) (*claims, string, error) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil, "", fmt.Errorf("missing bearer token")
	}
	raw := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	tok, err := a.verifier.Verify(r.Context(), raw)
	if err != nil {
		return nil, "", fmt.Errorf("invalid token: %w", err)
	}
	var c claims
	if err := tok.Claims(&c); err != nil {
		return nil, "", fmt.Errorf("decode claims: %w", err)
	}
	return &c, raw, nil
}

// discoveryDocument is the subset of the OIDC discovery response we need for a
// split-horizon deployment.
type discoveryDocument struct {
	JWKSURI string `json:"jwks_uri"`
}

func fetchDiscovery(ctx context.Context, base string) (discoveryDocument, error) {
	var doc discoveryDocument
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		strings.TrimRight(base, "/")+"/.well-known/openid-configuration", nil)
	if err != nil {
		return doc, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return doc, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return doc, fmt.Errorf("discovery returned %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return doc, err
	}
	if doc.JWKSURI == "" {
		return doc, fmt.Errorf("discovery document has no jwks_uri")
	}
	// The document points at the public host; rewrite the origin to the one we
	// can reach so the key set is fetched internally.
	if jwks, err := url.Parse(doc.JWKSURI); err == nil {
		if base, berr := url.Parse(strings.TrimRight(base, "/") + "/"); berr == nil {
			jwks.Scheme, jwks.Host = base.Scheme, base.Host
			doc.JWKSURI = jwks.String()
		}
	}
	return doc, nil
}

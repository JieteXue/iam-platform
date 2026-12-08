// Package api wires the HTTP surface of the IAM service.
package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/cache"
	"github.com/JieteXue/iam-platform/internal/github"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/mailer"
	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/notify"
	"github.com/JieteXue/iam-platform/internal/onboarding"
	"github.com/JieteXue/iam-platform/internal/openfga"
	"github.com/JieteXue/iam-platform/internal/secretbox"
	"github.com/JieteXue/iam-platform/internal/store"
)

type Server struct {
	store               *store.Store
	auth                *authn.Authenticator
	origins             []string
	authzEngine         string
	openfga             *openfga.Client
	cache               cache.Store
	cacheTTL            time.Duration
	cacheEnabled        bool
	registration        store.ProvisionPolicy
	notifier            notify.Sender
	publicBaseURL       string
	keycloak            *keycloak.Admin
	github              *github.Client
	githubTokenKey      *secretbox.Key
	githubCallbackURL   string
	githubReturnOrigins []string
	githubStarAllowAny  bool
	githubStarDailyCap  int
	statusProbes        []statusProbe
	statusMu            sync.Mutex
	statusCache         *statusSnapshot
	integrationOnce     sync.Once
	integrationJSON     []byte
	integrationMD       []byte
	integrationErr      error
	mailer              *mailer.Dispatcher
	inviter             *onboarding.Inviter
	publicRL            *publicRateLimiter
	telemetryRL         *publicRateLimiter
	oidcIssuer          string
	publicLoginClientID string

	// deviceMu guards deviceSeen, which keeps the browser User-Agent write to
	// once per session instead of one upsert per API call.
	deviceMu   sync.Mutex
	deviceSeen map[string]string

	// sessMu guards sessProbes: a browser token is only honoured while its
	// Keycloak session still exists, re-checked at most every 15s.
	sessMu     sync.Mutex
	sessProbes map[string]sessionProbe
}

type Options struct {
	Origins     []string
	AuthzEngine string
	OpenFGA     *openfga.Client
	Cache       cache.Store
	CacheTTL    time.Duration
	// Registration controls first-login provisioning of unknown OIDC identities.
	Registration store.ProvisionPolicy
	// Notifier sends invitation emails; nil falls back to a logging no-op.
	Notifier      notify.Sender
	PublicBaseURL string
	// Keycloak admin client for session management; nil disables those endpoints.
	Keycloak *keycloak.Admin
	// OIDCIssuer identifies which bound identity is the Keycloak subject.
	OIDCIssuer string
	// OIDCAdminRole is the realm role that marks a global administrator. It lets
	// a personal access token learn whether its owner may use the admin surface.
	OIDCAdminRole string
	// PublicLoginClientID is the browser client used for self-registration links.
	PublicLoginClientID string
	// GitHub credential vault. A nil client or key disables the feature.
	GitHub              *github.Client
	GitHubTokenKey      *secretbox.Key
	GitHubCallbackURL   string
	GitHubReturnOrigins []string
	GitHubStarAllowAny  bool
	GitHubStarDailyCap  int
	// StatusProbes adds public endpoints to /public/status ("name=url,...").
	StatusProbes string
	// Per-recipient mail throttle (min interval per kind, duplicate window, daily cap).
	EmailMinInterval  time.Duration
	EmailDedupeWindow time.Duration
	EmailDailyCap     int
	// PublicRateLimitRPM caps anonymous probes of the invitation and join-code
	// endpoints per client IP (0 disables). PublicRateLimitBurst is the bucket
	// capacity; a non-positive value falls back to 20.
	PublicRateLimitRPM   int
	PublicRateLimitBurst int
	// RateLimitCounter shares the public rate budget across replicas
	// (typically the Redis cache). Nil keeps the limit per-process.
	RateLimitCounter cache.Counter
}

func New(st *store.Store, auth *authn.Authenticator, origins []string) http.Handler {
	return NewWithOptions(st, auth, Options{Origins: origins, AuthzEngine: "sql"})
}

func NewWithOptions(st *store.Store, auth *authn.Authenticator, opts Options) http.Handler {
	metrics.RegisterStore(st)
	engine := opts.AuthzEngine
	if engine == "" {
		engine = "sql"
	}
	cacheEnabled := opts.Cache != nil
	cacheStore := opts.Cache
	if cacheStore == nil {
		cacheStore = cache.Noop{}
	}
	cacheTTL := opts.CacheTTL
	if cacheTTL <= 0 {
		cacheTTL = 30 * time.Second
	}
	adminRole := strings.TrimSpace(opts.OIDCAdminRole)
	if adminRole == "" {
		adminRole = "iam-admin"
	}
	// Personal access tokens authenticate as their owner. The API owns the
	// database, so it is the one that can answer "who is this token?".
	if auth != nil {
		auth.SetTokenResolver(func(ctx context.Context, secret string) (authn.Identity, bool) {
			u, tokenID, err := st.ResolveAPIToken(ctx, secret)
			if err != nil {
				return authn.Identity{}, false
			}
			meta, err := st.APITokenMeta(ctx, tokenID)
			if err != nil {
				return authn.Identity{}, false
			}
			var platforms []string
			for _, id := range meta.PlatformIDs {
				platforms = append(platforms, id.String())
			}
			issuer, subject, err := st.PrimaryIdentity(ctx, u.ID)
			if err != nil {
				issuer, subject = "iam", "pat:"+u.ID.String()
			}
			// A token is admin-capable only when its owner holds the admin realm
			// role AND the token is not restricted to specific platforms.
			globalAdmin := false
			if len(meta.PlatformIDs) == 0 && opts.Keycloak != nil && subject != "" {
				globalAdmin = patIsAdmin(ctx, cacheStore, cacheEnabled, cacheTTL, opts.Keycloak, subject, adminRole)
			}
			return authn.Identity{
				Username: u.Username, Email: u.Email, EmailVerified: u.EmailVerified,
				Subject: subject, Issuer: issuer, DisplayName: u.DisplayName, EmployeeID: u.EmployeeID,
				GlobalAdmin: globalAdmin,
				TokenID:     tokenID.String(), TokenName: meta.Name, TokenPrefix: meta.Prefix,
				TokenPlatforms: platforms, TokenExpiresAt: meta.ExpiresAt, Scopes: meta.Scopes,
			}, true
		})
	}
	notifier := opts.Notifier
	if notifier == nil {
		notifier = notify.Noop{}
	}
	registration := opts.Registration
	if registration.Mode == "" {
		registration = store.DefaultProvisionPolicy()
	}
	dispatcher := mailer.NewDispatcher(st, opts.EmailMinInterval, opts.EmailDedupeWindow, opts.EmailDailyCap)
	s := &Server{store: st, auth: auth, origins: opts.Origins, authzEngine: engine, openfga: opts.OpenFGA,
		cache: cacheStore, cacheTTL: cacheTTL, cacheEnabled: cacheEnabled, registration: registration,
		notifier: notifier, publicBaseURL: strings.TrimRight(opts.PublicBaseURL, "/"), keycloak: opts.Keycloak,
		oidcIssuer:          strings.TrimRight(strings.TrimSpace(opts.OIDCIssuer), "/"),
		publicLoginClientID: opts.PublicLoginClientID,
		github:              opts.GitHub,
		githubTokenKey:      opts.GitHubTokenKey,
		githubCallbackURL:   strings.TrimRight(opts.GitHubCallbackURL, "/"),
		githubReturnOrigins: opts.GitHubReturnOrigins,
		githubStarAllowAny:  opts.GitHubStarAllowAny,
		githubStarDailyCap:  opts.GitHubStarDailyCap,
		statusProbes:        parseStatusProbes(opts.StatusProbes),
		mailer:              dispatcher,
		inviter:             onboarding.NewInviter(st, dispatcher, opts.PublicBaseURL),
	}
	if opts.PublicRateLimitRPM > 0 {
		s.publicRL = newPublicRateLimiter(opts.PublicRateLimitRPM, opts.PublicRateLimitBurst, opts.RateLimitCounter)
		// Web Vitals: five samples per page view, several views a minute — a
		// telemetry budget ten times the token budget (at least 600/min).
		vitalsRPM := opts.PublicRateLimitRPM * 10
		if vitalsRPM < 600 {
			vitalsRPM = 600
		}
		s.telemetryRL = newPublicRateLimiter(vitalsRPM, 120, opts.RateLimitCounter)
	}
	return s.routes()
}

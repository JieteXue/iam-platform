package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/JieteXue/iam-platform/internal/attributes"
)

// integrationDoc is the public, machine-readable description of how a platform
// integrates with IAM. It is deliberately free of secrets and internal paths so
// it can be served anonymously and consumed by tools/LLMs.
func (s *Server) integrationDoc() map[string]any {
	issuer := strings.TrimRight(s.oidcIssuer, "/")
	portal := strings.TrimRight(s.publicBaseURL, "/")
	base := portal
	if base == "" {
		base = "https://iam.example.com"
	}
	return map[string]any{
		"version":          9,
		"name":             "IAM",
		"portal":           base,
		"issuer":           issuer,
		"account_url":      base + "/#/account",
		"human_docs":       base + "/#/docs",
		"discovery":        base + "/.well-known/iam-integration.json",
		"description":      "Central identity + authorization for IAM platforms. Platforms sign users in through IAM (SSO) or, while migrating, keep a local login and only ask IAM for permissions.",
		"recommended_mode": "sso",
		"standard_path": map[string]any{
			"authentication": "OIDC against the IAM realm (SSO); no local passwords or registration forms",
			"authorization":  "server-side POST /api/v1/authorization/check before every write; never trust browser roles",
			"accounts":       "IAM is the only account store; disable/delete once, everywhere",
			"transition":     "Authorization-only (local login) is transitional: keep it while accounts migrate, then move to SSO",
		},
		"modes": []map[string]any{
			{"id": "sso", "name": "SSO", "name_en": "OIDC sign-in", "status": "recommended",
				"summary": "Login through Keycloak; IAM owns accounts, passwords, email verification and permissions."},
			{"id": "authorization", "name": "Authorization only", "name_en": "Local login + IAM checks", "status": "transitional",
				"summary": "Keep your own login for now; still call /api/v1/authorization/check before writes."},
			{"id": "directory", "name": "Directory sync", "name_en": "Read-only users/orgs", "status": "optional",
				"summary": "Read IAM users and groups; no per-request decisions."},
		},
		"oidc": map[string]any{
			"issuer":        issuer,
			"authorize":     issuer + "/protocol/openid-connect/auth",
			"token":         issuer + "/protocol/openid-connect/token",
			"logout":        issuer + "/protocol/openid-connect/logout",
			"userinfo":      issuer + "/protocol/openid-connect/userinfo",
			"scopes":        []string{"openid"},
			"legacy_scopes": []string{"openid", "profile", "email"},
			"pkce":          "S256 (required for browser clients)",
			"client":        "confidential client <platform>-web with redirect URI https://<domain>/oidc/callback",
			"account":       base + "/#/account",
			"after_login":   "GET /api/v1/me/profile with the user's access token (provisions/links the IAM user)",
		},
		"endpoints": []map[string]any{
			{"id": "authorization_check", "method": "POST", "path": "/api/v1/authorization/check",
				"auth": "service client (client_credentials) scoped to this platform",
				"request": map[string]any{"user_id": "uuid", "platform": "platform-code",
					"resource": map[string]any{"type": "string", "id": "string"}, "action": "permission.code"},
				"response": map[string]any{"allowed": "bool", "decision_id": "uuid", "reason": "string",
					"policy_version": "int", "sources": "array"}},
			{"id": "authorization_check_batch", "method": "POST", "path": "/api/v1/authorization/check-batch",
				"auth": "service client", "request": map[string]any{"checks": "array of check objects"}, "max": 100},
			{"id": "me_profile", "method": "GET", "path": "/api/v1/me/profile", "auth": "end-user access token",
				"response": map[string]any{"user": "id, username, display_name, email, employee_id, status, email_verified",
					"profile": "first_name, last_name, chinese_name", "identity": "issuer, subject"}},
			{"id": "me_memberships", "method": "GET", "path": "/api/v1/me/memberships", "auth": "end-user access token"},
		},
		"agent_api": map[string]any{
			"summary":  "Agent-facing API a platform may expose so personal access tokens can act on it through IAM.",
			"base":     "{platform base_url}/iam/v1",
			"auth":     "IAM calls with a short-lived exchanged user token (Authorization: Bearer …) plus X-IAM-Platform / X-IAM-Action / X-IAM-Subject headers.",
			"actions":  []string{"profile.read", "<type>.list", "<type>.get", "<type>.create", "<type>.update", "<type>.delete"},
			"register": "Console → platform detail → Agent API: base_url, audience (<code>-web), profile toggle, resource types × verbs.",
			"proxy":    "POST /api/v1/integrations/{platformCode}/invoke (PAT only) with {action,id,query,data}; returns {status, body}.",
			"requires": "Keycloak token exchange (requested_subject + aud=platform); until enabled the proxy returns 502 integration_exchange_failed.",
		},
		"rules": map[string]any{
			"username":   "letters, digits and single hyphens, 1-39 chars, no leading/trailing hyphen; stored with the user's casing, matched case-insensitively",
			"activation": "email must be verified before an IAM account exists; new accounts need a real name and a student/staff id",
			"errors": map[string]string{
				"401":                       "missing/invalid token",
				"403 email_not_verified":    "the user has not verified their mailbox yet",
				"403 profile_incomplete":    "real name or student/staff id missing in the Keycloak profile",
				"403 client is not allowed": "the service client is not scoped to this platform",
			},
			"caching":         "authorization decisions may be cached up to 30 seconds; never cache across users",
			"source_of_truth": "IAM decisions are authoritative; never trust roles sent by the browser",
		},
		"updated": "2026-12-07",
		"quickstart": map[string]string{
			"curl": `TOKEN=$(curl -s -d grant_type=client_credentials -d client_id=$IAM_OPS_CLIENT_ID \
  -d client_secret=$IAM_OPS_CLIENT_SECRET \
  https://iam.example.com/auth/realms/main/protocol/openid-connect/token \
  | jq -r .access_token)
curl -s https://iam.example.com/api/v1/authorization/check \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"user_id":"<uuid>","platform":"<code>","resource":{"type":"doc","id":""},"action":"<permission>"}'`,
			"javascript": `const res = await fetch("https://iam.example.com/api/v1/authorization/check", {
  method: "POST",
  headers: { Authorization: ` + "`Bearer ${serviceToken}`" + `, "Content-Type": "application/json" },
  body: JSON.stringify({ user_id, platform: "<code>",
    resource: { type: "doc", id: "" }, action: "<permission>" }),
});
const { allowed } = await res.json();`,
			"python": `requests.post("https://iam.example.com/api/v1/authorization/check",
    headers={"Authorization": f"Bearer {service_token}"},
    json={"user_id": user_id, "platform": "<code>",
          "resource": {"type": "doc", "id": ""}, "action": "<permission>"},
    timeout=5).json()["allowed"]`,
		},
		"faq": []map[string]string{
			{"q": "How do I get a service token?", "a": "IAM issues a platform-scoped confidential client (iam-ops-<code>) with client_credentials; the token endpoint is the target realm, not master."},
			{"q": "Can I trust roles from the browser?", "a": "No. Always call /authorization/check server-side before a write; the check is cached 30 seconds at most."},
			{"q": "Why is a new role denied right away?", "a": "Bindings are projected to OpenFGA asynchronously; allow up to 60 seconds or run iam-reconcile -repair."},
			{"q": "Do usernames keep their case?", "a": "Yes. They are stored and displayed as typed but matched case-insensitively; Jet and jet cannot coexist."},
			{"q": "What blocks a first login?", "a": "An unverified mailbox (403 email_not_verified) or a missing real name / student-staff id (403 profile_incomplete)."},
			{"q": "How do legacy accounts move?", "a": "Create them as pending activations (no password, required action UPDATE_PASSWORD) and let users set a password via forgot-password."},
		},
		"glossary": map[string]string{
			"platform":    "A top-level product (calendar, teaching, research…) identified by a stable lowercase code.",
			"permission":  "An atomic action code owned by a platform, e.g. calendar.edit.",
			"role":        "A named set of permissions inside one platform.",
			"binding":     "A user or group → role assignment. Platform bindings apply to the whole platform; resource bindings narrow to one project/resource.",
			"super_admin": "The platform owner role; automatically allowed for every permission of that platform.",
			"projection":  "The OpenFGA tuples derived from IAM bindings and used for fast decisions.",
		},
		"changelog": []map[string]string{
			{"version": "9", "date": "2026-12-07", "notes": "Platform API integrations: a platform registers a standard adapter at {base_url}/iam/v1 (GET /profile, and list/get/create/update/delete per resource type) and declares which types/verbs it implements. A personal access token then carries fine-grained, per-platform action grants; IAM proxies the call on the user's behalf using a Keycloak token exchange (requested_subject + aud=platform). Tokens also now carry a GitHub-style scope set (profile/sessions/tokens/github/platform/admin, each read/write)."},
			{"version": "8", "date": "2026-12-02", "notes": "GitHub starring is open by default: only repositories an administrator explicitly blocks are refused (403 repo_blocked). Each user has a daily star budget (429 star_quota_exceeded, visible as star_quota on /github/connection). Unstarring always works."},
			{"version": "7", "date": "2026-12-02", "notes": "A platform declares which user attributes it needs; IAM only puts those claims in the token and only returns them from /api/v1/me/profile. Declared clients request scope=openid. Attributes are grouped (basic, contact, profile, third party) and graded L1 self-service / L2 administrator approval / L3 approval with reason. github_login is available for platforms that ask for it."},
			{"version": "6", "date": "2026-12-01", "notes": "GitHub is link-only. It can no longer be used to sign in; linking and unlinking stay available in the console under My account → Security. GitHub never creates an account and never overwrites the IAM email or name."},
			{"version": "5", "date": "2026-12-01", "notes": "GitHub can be linked to an IAM account and then used to sign in. Linking is started from the account page while signed in; GitHub never creates an account on its own, and it never overwrites the IAM email or name. Accounts can unlink GitHub at any time."},
			{"version": "4", "date": "2026-12-01", "notes": "Sign in with a username, email or student/staff id. Ending a session stops that browser's API access within about 15 seconds instead of waiting for its access token to expire; the console names the browser behind each session. The console also has a phone shell (tab bar, bottom sheets) and paginated people/audit lists."},
			{"version": "3", "date": "2026-11-30", "notes": "Organizations are gone. Groups are the only people container and the only hierarchy (a child group inherits its parents' roles); platform roles always apply to the whole platform."},
			{"version": "2", "date": "2026-11-30", "notes": "Self-service platforms: a person can apply for a platform or to administer an existing one, decided by a global administrator or that platform's primary administrator. Login callbacks and the client secret are editable at any time. Usernames and profile fields follow the identity provider on every sign-in. The contract text is English throughout."},
			{"version": "1", "date": "2026-11-28", "notes": "Initial public contract: modes, OIDC, check API, rules, onboarding, acceptance."},
		},
		"attributes": map[string]any{
			"catalog":  attributeCatalog(),
			"defaults": attributes.DefaultBundle(),
			"levels": map[string]string{
				"L1": "granted by the platform's primary administrator, effective immediately",
				"L2": "requires a global IAM administrator approval",
				"L3": "requires a global IAM administrator approval and a written reason",
				"L4": "never shared as an attribute",
			},
			"scope":    "Declared platforms request scope=openid; the claims below are added by IAM. Legacy platforms keep openid profile email.",
			"always":   []string{"sub", "iss", "user.status"},
			"endpoint": "/api/v1/me/profile returns only the granted fields; unrequested keys are omitted, not empty",
		},
		"template": "Platform code:\nDisplay name:\nOwners (IAM username / email, one or more):\nPermission codes (platform.action):\nRole -> permissions:\nMode: SSO (recommended) / authorization only (transitional) / directory sync (optional)\n(SSO) Redirect URI: https://<domain>/oidc/callback\n(SSO) Post-logout URL:\nHow the backend reaches IAM: public / loopback\nData classification (public / internal):\nTechnical contact / business contact:\nTarget go-live:\n",
		"onboarding": map[string]any{
			"platform_team_sends": []string{"platform code (lowercase, stable)", "display name",
				"owners (IAM usernames/emails)", "permission codes (platform.action)",
				"role -> permission mapping", "mode (SSO / authorization-only / directory)", "(SSO) redirect + post-logout URIs",
				"(A) how the backend reaches IAM (public or loopback)",
				"data classification", "technical + business contact"},
			"iam_team_configures": []string{"platform + owner bindings", "permissions and roles",
				"platform-scoped service client (iam-ops-<code>)", "(B) OIDC client <code>-web",
				"projection to OpenFGA", "(optional) legacy account migration as pending activations"},
			"acceptance": []string{"no token -> 401", "allowed / denied both answered without errors",
				"disabled account loses write access within 30s", "(B) login + first /me/profile + logout",
				"case-insensitive login, no duplicate accounts", "audit entries visible"},
		},
	}
}

// integrationInfo serves the machine-readable contract as JSON. Both payloads
// are built once: the document is static per process and agents/LLMs fetch it
// repeatedly.
func (s *Server) integrationInfo(w http.ResponseWriter, r *http.Request) {
	body, _, err := s.integrationPayloads()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(body)
}

func (s *Server) integrationPayloads() ([]byte, []byte, error) {
	s.integrationOnce.Do(func() {
		doc := s.integrationDoc()
		body, err := json.Marshal(doc)
		if err != nil {
			s.integrationErr = err
			return
		}
		s.integrationJSON = body
		s.integrationMD = buildIntegrationMarkdown(doc)
	})
	return s.integrationJSON, s.integrationMD, s.integrationErr
}

// integrationMarkdown serves the same contract as Markdown for humans and LLMs.
func (s *Server) integrationMarkdown(w http.ResponseWriter, r *http.Request) {
	_, body, err := s.integrationPayloads()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(body)
}

func buildIntegrationMarkdown(doc map[string]any) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s — platform integration\n\n", doc["name"])
	fmt.Fprintf(&b, "%s\n\n", doc["description"])
	fmt.Fprintf(&b, "- Portal: %s\n- Issuer: %s\n- Account page: %s\n- JSON: %s/api/v1/public/integration\n\n",
		doc["portal"], doc["issuer"], doc["account_url"], strings.TrimRight(doc["portal"].(string), "/"))

	b.WriteString("## Recommended path\n\n")
	b.WriteString("All platforms should sign users in through IAM (OIDC, SSO) and ask IAM for permissions on every write. Authorization-only (local login) is transitional.\n\n")
	b.WriteString("## Modes\n\n")
	for _, m := range doc["modes"].([]map[string]any) {
		fmt.Fprintf(&b, "- **%s** (%s): %s\n", m["name"], m["id"], m["summary"])
	}

	b.WriteString("\n## OIDC (SSO)\n\n")
	oidc := doc["oidc"].(map[string]any)
	for _, key := range []string{"issuer", "authorize", "token", "logout", "userinfo", "client", "after_login"} {
		fmt.Fprintf(&b, "- %s: `%v`\n", key, oidc[key])
	}
	fmt.Fprintf(&b, "- scopes: `openid` (declared attributes are added as claims; legacy platforms keep `openid profile email`)\n- PKCE: %v\n", oidc["pkce"])

	b.WriteString("\n## Shared user attributes\n\n")
	b.WriteString("A platform declares the fields it needs. IAM adds exactly those claims to the token and returns only those keys from `/api/v1/me/profile`.\n\n")
	b.WriteString("| key | category | level | claim |\n|---|---|---|---|\n")
	for _, g := range doc["attributes"].(map[string]any)["catalog"].([]attributes.Group) {
		for _, a := range g.Attributes {
			claim := a.Claim
			if claim == "" {
				claim = "—"
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s | `%s` |\n", a.Key, g.Name, a.Level, claim)
		}
	}
	b.WriteString("\nAlways present: `sub`, `iss`, `user.status`. L1 is granted by the platform's primary administrator; L2/L3 need a global IAM administrator, and L3 also needs a written reason.\n")

	b.WriteString("\n## Endpoints\n\n")
	for _, ep := range doc["endpoints"].([]map[string]any) {
		fmt.Fprintf(&b, "### %s\n\n`%s %s` — auth: %s\n\n", ep["id"], ep["method"], ep["path"], ep["auth"])
		if req, ok := ep["request"]; ok {
			fmt.Fprintf(&b, "Request: `%v`\n\n", req)
		}
		if resp, ok := ep["response"]; ok {
			fmt.Fprintf(&b, "Response: `%v`\n\n", resp)
		}
	}
	b.WriteString("```bash\ncurl -s " + strings.TrimRight(doc["portal"].(string), "/") +
		"/api/v1/authorization/check \\\n  -H \"Authorization: Bearer $TOKEN\" -H 'Content-Type: application/json' \\\n" +
		"  -d '{\"user_id\":\"<uuid>\",\"platform\":\"<code>\",\"resource\":{\"type\":\"doc\",\"id\":\"\"},\"action\":\"<permission>\"}'\n```\n")

	b.WriteString("\n## Quickstart\n\n```bash\n")
	b.WriteString(doc["quickstart"].(map[string]string)["curl"])
	b.WriteString("\n```\n\n```javascript\n")
	b.WriteString(doc["quickstart"].(map[string]string)["javascript"])
	b.WriteString("\n```\n\n```python\n")
	b.WriteString(doc["quickstart"].(map[string]string)["python"])
	b.WriteString("\n```\n")

	b.WriteString("\n## Rules\n\n")
	rules := doc["rules"].(map[string]any)
	fmt.Fprintf(&b, "- username: %s\n- activation: %s\n- caching: %s\n- %s\n",
		rules["username"], rules["activation"], rules["caching"], rules["source_of_truth"])
	b.WriteString("\n| status | meaning |\n|---|---|\n")
	for code, meaning := range rules["errors"].(map[string]string) {
		fmt.Fprintf(&b, "| %s | %s |\n", code, meaning)
	}

	b.WriteString("\n## Onboarding\n\n### Platform team sends\n\n")
	for _, item := range doc["onboarding"].(map[string]any)["platform_team_sends"].([]string) {
		fmt.Fprintf(&b, "- %s\n", item)
	}
	b.WriteString("\n### IAM team configures\n\n")
	for _, item := range doc["onboarding"].(map[string]any)["iam_team_configures"].([]string) {
		fmt.Fprintf(&b, "- %s\n", item)
	}
	b.WriteString("\n### Acceptance\n\n")
	for _, item := range doc["onboarding"].(map[string]any)["acceptance"].([]string) {
		fmt.Fprintf(&b, "- [ ] %s\n", item)
	}

	b.WriteString("\n## FAQ\n\n")
	for _, item := range doc["faq"].([]map[string]string) {
		fmt.Fprintf(&b, "**%s**\n\n%s\n\n", item["q"], item["a"])
	}

	return []byte(b.String())
}

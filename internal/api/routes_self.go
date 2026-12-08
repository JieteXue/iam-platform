package api

import "github.com/go-chi/chi/v5"

// selfRoutes serves the signed-in person: profile, owned platforms and the
// platform administration surface they are allowed to use.
func (s *Server) selfRoutes(r chi.Router) {
	r.Get("/me/profile", s.getMyProfile)
	r.Get("/me/profile/completion", s.getProfileCompletion)
	r.Put("/me/profile/completion", s.putProfileCompletion)
	r.Patch("/me/profile", s.updateMyProfile)
	r.Get("/me/platforms", s.listMyPlatforms)
	r.Get("/me/memberships", s.listMyMemberships)
	r.Get("/me/groups", s.listMyGroups)
	r.Get("/me/directory/users/{username}", s.lookupDirectoryUser)
	r.Get("/me/roles", s.listMyRoles)
	r.Get("/me/permissions", s.listMyPermissions)
	r.Get("/me/authorization-sources", s.myAuthorizationSources)
	r.Get("/me/api-tokens", s.listMyAPITokens)
	r.Post("/me/api-tokens", s.createMyAPIToken)
	r.Patch("/me/api-tokens/{id}", s.renameMyAPIToken)
	r.Post("/me/api-tokens/{id}/regenerate", s.regenerateMyAPIToken)
	r.Delete("/me/api-tokens/{id}", s.deleteMyAPIToken)

	r.Get("/me/admin-requests", s.listMyAdminRequests)
	r.Get("/me/integrations", s.listMyIntegrations)
	r.Post("/integrations/{platformCode}/invoke", s.invokePlatformIntegration)
	r.Get("/me/platform-requests", s.listMyPlatformRequests)
	r.Post("/me/platform-requests", s.createMyPlatformRequest)
	r.Get("/attributes", s.listAttributes)
	r.Get("/group-filter-templates", s.listFilterTemplates)
	r.Post("/github/connect", s.githubConnect)
	r.Get("/github/connection", s.githubConnection)
	r.Post("/github/disconnect", s.githubDisconnect)
	r.Get("/github/starred", s.githubStarred)
	r.Put("/github/starred/{owner}/{repo}", s.githubStar)
	r.Delete("/github/starred/{owner}/{repo}", s.githubUnstar)
	r.Get("/me/linked-identities", s.listMyLinkedIdentities)
	r.Post("/me/linked-identities/{provider}/unlink", s.unlinkMyLinkedIdentity)
	r.Get("/me/applications", s.listMyApplications)
	r.Delete("/me/applications/{clientId}", s.signOutMyApplication)
	r.Get("/me/activity", s.listMyActivity)
	r.Get("/me/sessions", s.listMySessions)
	r.Post("/me/logout-all", s.logoutMySessions)
	r.Delete("/me/sessions/{sessionId}", s.logoutMySession)

	r.Route("/platform-admin/{platformId}", func(r chi.Router) {
		r.Use(s.requirePlatformAdmin)
		s.platformAdminRoutes(r)
	})
}

// publicRoutes needs no authentication (invitation landing page, service meta).
func (s *Server) publicRoutes(r chi.Router) {
	r.Get("/meta", s.meta)
	r.Get("/public/registration-info", s.registrationInfo)
	r.Get("/public/invitations/{token}", s.limitPublic("invitations", s.previewInvitation))
	r.Get("/public/integration", s.integrationInfo)
	r.Get("/public/integration.md", s.integrationMarkdown)
	r.Post("/public/vitals", s.limitTelemetry("vitals", s.reportWebVital))
	r.Get("/public/status", s.limitPublic("status", s.publicStatus))
	r.Post("/public/csp-report", s.reportCSP)
	r.Get("/github/callback", s.githubCallback)
	s.publicJoinCodeRoutes(r)
}

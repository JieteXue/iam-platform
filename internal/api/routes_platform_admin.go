package api

import "github.com/go-chi/chi/v5"

// platformAdminRoutes is mounted under /platform-admin/{platformId} after
// requirePlatformAdmin has verified the caller is a super administrator of that
// platform (or a global administrator).
func (s *Server) platformAdminRoutes(r chi.Router) {
	r.Get("/summary", s.platformAdminSummary)
	r.Get("/audit", s.listPlatformAudit)
	r.Get("/integration", s.getPlatformIntegration)
	r.Put("/integration", s.putPlatformIntegration)
	r.Post("/integration/test", s.testPlatformIntegration)
	s.joinCodeRoutes(r)
	s.platformReportRoutes(r)

	// Delivery providers: a platform administrator maintains their own SMTP
	// rows. Global (shared) providers are read-only through this surface.
	r.Get("/notify-providers", s.platformListNotifyProviders)
	r.Post("/notify-providers", s.platformCreateNotifyProvider)
	r.Get("/notify-providers/{id}", s.platformGetNotifyProvider)
	r.Patch("/notify-providers/{id}", s.platformUpdateNotifyProvider)
	r.Delete("/notify-providers/{id}", s.platformDeleteNotifyProvider)
	r.Post("/notify-providers/{id}/test", s.platformTestNotifyProvider)

	r.Get("/webhooks", s.platformListWebhooks)
	r.Post("/webhooks", s.platformCreateWebhook)
	r.Get("/webhooks/{webhookId}", s.platformGetWebhook)
	r.Patch("/webhooks/{webhookId}", s.platformUpdateWebhook)
	r.Delete("/webhooks/{webhookId}", s.platformDeleteWebhook)
	r.Post("/webhooks/{webhookId}/rotate-secret", s.platformRotateWebhookSecret)
	r.Post("/webhooks/{webhookId}/test", s.platformTestWebhook)
	r.Get("/webhooks/{webhookId}/deliveries", s.platformListWebhookDeliveries)
	r.Post("/webhooks/{webhookId}/deliveries/{deliveryId}/retry", s.platformRetryWebhookDelivery)

	r.Get("/invitations", s.listPlatformInvitations)
	r.Post("/invitations", s.createPlatformInvitation)
	r.Delete("/invitations/{invitationId}", s.revokePlatformInvitation)
	r.Post("/invitations/{invitationId}/resend", s.resendPlatformInvitation)

	// Owners are platform identity: read-only here. Adding or removing an owner
	// is a global administrator action (/api/v1/platforms/{id}/owners), so a
	// platform super administrator cannot mint a peer.
	r.Get("/owners", s.listPlatformOwners)

	// Administrators: only the 平台主管理员 may appoint, remove or hand over.
	r.Post("/admins", s.addPlatformAdmin)
	r.Delete("/admins/{userId}", s.removePlatformAdmin)
	r.Put("/primary-owner", s.transferPrimaryOwner)
	// Sign-in settings: the <code>-web client the app logs in with.
	r.Get("/oidc", s.getPlatformOIDC)
	r.Put("/oidc", s.setPlatformOIDC)
	r.Post("/oidc/rotate-secret", s.rotatePlatformOIDCSecret)
	r.Get("/requests", s.listPlatformAdminRequests)
	r.Post("/requests/{requestId}/approve", s.approvePlatformAdminRequest)
	r.Post("/requests/{requestId}/reject", s.rejectPlatformAdminRequest)

	r.Get("/roles", s.platformAdminListRoles)
	r.Post("/roles/{roleId}/disable", s.platformAdminDisableRole)
	r.Post("/roles/{roleId}/enable", s.platformAdminEnableRole)
	r.Post("/roles", s.platformAdminCreateRole)
	r.Patch("/roles/{roleId}", s.platformAdminUpdateRole)
	r.Delete("/roles/{roleId}", s.platformAdminDeleteRole)
	r.Get("/roles/{roleId}/permissions", s.platformAdminRolePermissions)
	r.Put("/roles/{roleId}/permissions", s.platformAdminSetRolePermissions)
	r.Get("/permissions", s.platformAdminListPermissions)
	r.Post("/permissions", s.platformAdminCreatePermission)
	r.Patch("/permissions/{permissionId}", s.platformAdminUpdatePermission)
	r.Delete("/permissions/{permissionId}", s.platformAdminDeletePermission)
	r.Post("/permissions/{permissionId}/disable", s.platformAdminDisablePermission)
	r.Post("/permissions/{permissionId}/enable", s.platformAdminEnablePermission)
	r.Get("/resources", s.platformAdminListResources)
	r.Post("/resources", s.platformAdminCreateResource)
	r.Post("/resources/{resourceId}/disable", s.platformAdminDisableResource)
	r.Post("/resources/{resourceId}/enable", s.platformAdminEnableResource)

	r.Get("/users", s.platformAdminListUsers)
	// Read-only: a platform administrator sees the sign-ins of people who hold
	// access in this platform, filtered to this platform's own client.
	r.Get("/members/{userId}/sessions", s.platformMemberSessions)

	r.Get("/groups", s.platformAdminListGroups)
	r.Post("/groups/{groupId}/disable", s.platformAdminDisableGroup)
	r.Post("/groups/{groupId}/enable", s.platformAdminEnableGroup)
	r.Post("/groups", s.platformAdminCreateGroup)
	r.Post("/groups/{groupId}/move", s.platformAdminMoveGroup)
	r.Post("/groups/{groupId}/duplicate", s.platformAdminDuplicateGroup)
	r.Patch("/groups/{groupId}", s.platformAdminUpdateGroup)
	r.Delete("/groups/{groupId}", s.platformAdminDeleteGroup)
	r.Post("/groups/import", s.platformAdminImportGroups)
	r.Get("/groups/export", s.platformAdminExportGroups)
	r.Get("/group-sources", s.platformAdminGroupSources)
	r.Get("/group-sources/{sourceGroupId}/members", s.platformAdminSourceMembers)
	r.Post("/groups/member-filter/preview", s.platformAdminPreviewFilter)
	r.Get("/groups/{groupId}/inclusions", s.platformAdminListInclusions)
	r.Post("/groups/{groupId}/inclusions", s.platformAdminCreateInclusion)
	r.Post("/groups/{groupId}/inclusions/{inclusionId}/{action}", s.platformAdminInclusionOp)
	r.Delete("/groups/{groupId}/inclusions/{inclusionId}", s.platformAdminInclusionOp)
	r.Post("/groups/{groupId}/members/filter", s.platformAdminApplyFilter)
	r.Post("/groups/{groupId}/member-filter/impact", s.platformAdminMemberFilterImpact)
	r.Post("/groups/{groupId}/member-filter/diff", s.platformAdminMemberFilterDiff)
	r.Get("/filter-templates", s.listFilterTemplates)
	r.Post("/filter-templates", s.platformCreateFilterTemplate)
	r.Delete("/filter-templates/{id}", s.platformDeleteFilterTemplate)
	r.Patch("/filter-templates/{id}", s.platformRenameFilterTemplate)
	r.Get("/groups/{groupId}/members", s.platformAdminGroupMembers)
	r.Post("/groups/{groupId}/members", s.platformAdminAddGroupMember)
	r.Post("/groups/{groupId}/members/import", s.platformAdminImportGroupMembers)
	r.Get("/groups/{groupId}/members/export", s.platformAdminExportGroupMembers)
	r.Delete("/groups/{groupId}/members/{userId}", s.platformAdminRemoveGroupMember)

	r.Get("/bindings", s.platformAdminListBindings)
	r.Get("/user-bindings", s.platformAdminListUserBindings)
	r.Post("/user-bindings", s.platformAdminGrantUserBindings)
	r.Delete("/user-bindings", s.platformAdminRevokeUserBindings)
	r.Post("/bindings", s.platformAdminCreateBinding)
	r.Delete("/bindings/{bindingId}", s.platformAdminRevokeBinding)
}

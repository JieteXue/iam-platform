package api

import "github.com/go-chi/chi/v5"

// notifyProviderRoutes is the global-administrator surface for delivery
// providers. The parent router mounts it inside the admin group at
// /api/v1/notify-providers.
func (s *Server) notifyProviderRoutes(r chi.Router) {
	r.Get("/notify-providers", s.listNotifyProviders)
	r.Post("/notify-providers", s.createNotifyProvider)
	r.Get("/notify-providers/{id}", s.getNotifyProvider)
	r.Patch("/notify-providers/{id}", s.updateNotifyProvider)
	r.Delete("/notify-providers/{id}", s.deleteNotifyProvider)
	r.Post("/notify-providers/{id}/test", s.testNotifyProvider)
}

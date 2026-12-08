package api

import "github.com/go-chi/chi/v5"

// joinCodeRoutes is the platform-admin surface for the activation channel.
func (s *Server) joinCodeRoutes(r chi.Router) {
	r.Get("/join-codes", s.listJoinCodes)
	r.Post("/join-codes", s.createJoinCode)
	r.Post("/join-codes/{joinCodeId}/disable", s.disableJoinCode)
	r.Get("/join-registrations", s.listJoinRegistrations)
	r.Post("/join-registrations/{registrationId}/approve", s.approveJoinRegistration)
	r.Post("/join-registrations/{registrationId}/reject", s.rejectJoinRegistration)
}

// publicJoinCodeRoutes is the anonymous activation/registration channel.
func (s *Server) publicJoinCodeRoutes(r chi.Router) {
	r.Get("/public/join-codes/{code}", s.limitPublic("join_codes", s.publicJoinCodeInfo))
	r.Post("/public/join-codes/{code}/registrations", s.limitPublic("join_register", s.publicJoinRegister))
}

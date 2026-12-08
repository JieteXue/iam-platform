package api

import "github.com/go-chi/chi/v5"

// scimRoutes is the SCIM 2.0 surface (RFC 7644) for Users and Groups.
//
// Mounted by the parent under /api/v1/scim/v2 inside the admin audience, so the
// caller is a machine identity holding the iam-admin realm role.
func (s *Server) scimRoutes(r chi.Router) {
	r.Get("/ServiceProviderConfig", s.scimServiceProviderConfig)
	r.Get("/ResourceTypes", s.scimResourceTypes)
	r.Get("/Schemas", s.scimSchemas)

	// SCIM clients call the collection URL without a trailing slash.
	r.Get("/Users", s.scimListUsers)
	r.Post("/Users", s.scimCreateUser)
	r.Get("/Users/{id}", s.scimGetUser)
	r.Patch("/Users/{id}", s.scimPatchUser)
	r.Delete("/Users/{id}", s.scimDeleteUser)

	r.Get("/Groups", s.scimListGroups)
	r.Post("/Groups", s.scimCreateGroup)
	r.Get("/Groups/{id}", s.scimGetGroup)
	r.Patch("/Groups/{id}", s.scimPatchGroup)
	r.Delete("/Groups/{id}", s.scimDeleteGroup)
}

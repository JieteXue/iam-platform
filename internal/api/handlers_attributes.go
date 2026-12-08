package api

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/attributes"
)

// listAttributes publishes the attribute catalog: what exists, how sensitive
// it is and whether a platform already receives it. Values are never included.
func (s *Server) listAttributes(w http.ResponseWriter, r *http.Request) {
	// The catalog is public to every signed-in caller, including service and
	// machine tokens that never had an IAM profile provisioned.
	writeJSON(w, http.StatusOK, map[string]any{
		"categories": attributes.Categories(),
		"groups":     attributes.Grouped(),
		"defaults":   attributes.DefaultBundle(),
		"levels": map[string]string{
			"L1": "granted by the platform's primary administrator",
			"L2": "requires a global administrator approval",
			"L3": "requires a global administrator approval and a reason",
			"L4": "never shared",
		},
	})
}

// attributeCatalog is the compact view embedded in platform responses.
func attributeCatalog() []attributes.Group {
	return attributes.Grouped()
}

// attributeScope is the scope string the platform's app must request.
func attributeScope(attrs []string) string {
	if attrs == nil {
		return "openid profile email"
	}
	return "openid"
}

// pendingAttributes returns the proposed list of an open change request.
func (s *Server) pendingAttributes(r *http.Request, platformID uuid.UUID) any {
	attrs, id, err := s.store.PendingAttributesRequest(r.Context(), platformID)
	if err != nil {
		return nil
	}
	return map[string]any{"request_id": id, "attributes": attrs}
}

// callerUserID resolves the signed-in person to an IAM row, best effort.
func (s *Server) callerUserID(r *http.Request) uuid.UUID {
	if res, err := s.provisionCaller(r); err == nil {
		return res.User.ID
	}
	return uuid.Nil
}

// syncAttributeMappers rewrites the platform client's token mappers.
func (s *Server) syncAttributeMappers(r *http.Request, clientID string, attrs []string) error {
	if s.keycloak == nil {
		return nil
	}
	return s.keycloak.SyncProfileMappers(r.Context(), clientID, attrs, attrs != nil)
}

// attributeChangeNeedsApproval reports whether a proposed list must be reviewed
// by a global administrator: switching off legacy mode (current == nil) or
// adding any L2/L3 attribute. Removals and L1-only additions apply directly.
func attributeChangeNeedsApproval(current, proposed []string) bool {
	if current == nil {
		return true
	}
	granted := map[string]bool{}
	for _, key := range attributes.Expand(current) {
		granted[key] = true
	}
	added := make([]string, 0)
	for _, key := range attributes.Expand(proposed) {
		if !granted[key] {
			added = append(added, key)
		}
	}
	return attributes.RequiresApproval(added)
}

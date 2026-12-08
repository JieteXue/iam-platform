package api

import (
	"context"
	"log"

	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

// applyAuthzEngine keeps SQL authoritative in shadow mode and optionally
// requires OpenFGA to confirm the projected relation in openfga mode.
func (s *Server) applyAuthzEngine(ctx context.Context, decision model.Decision) (model.Decision, error) {
	if s.authzEngine == "sql" || s.openfga == nil {
		return decision, nil
	}
	fgaAllowed, err := s.openfgaDecision(ctx, decision)
	if s.authzEngine == "shadow" {
		if err != nil {
			metrics.IncOpenFGACheck("error")
			log.Printf("openfga shadow error user=%s platform=%s action=%s: %v", decision.UserID, decision.Platform, decision.Action, err)
			return decision, nil
		}
		if fgaAllowed {
			metrics.IncOpenFGACheck("allow")
		} else {
			metrics.IncOpenFGACheck("deny")
		}
		if fgaAllowed != decision.Allowed {
			metrics.IncShadowMismatch()
			log.Printf("openfga shadow mismatch user=%s platform=%s action=%s sql=%v openfga=%v sources=%d",
				decision.UserID, decision.Platform, decision.Action, decision.Allowed, fgaAllowed, len(decision.Sources))
		}
		return decision, nil
	}
	// openfga mode: SQL resolved candidate roles and scope; OpenFGA must confirm
	// that the subject still has the projected assignee relation.
	if err != nil {
		metrics.IncOpenFGACheck("error")
		return decision, err
	}
	if decision.Allowed && !fgaAllowed {
		decision.Allowed = false
		decision.Reason = "OpenFGA denied the projected relation"
		metrics.IncOpenFGACheck("deny")
	} else if decision.Allowed {
		metrics.IncOpenFGACheck("allow")
	} else {
		metrics.IncOpenFGACheck("deny")
	}
	return decision, nil
}

func (s *Server) openfgaDecision(ctx context.Context, decision model.Decision) (bool, error) {
	if s.openfga == nil || len(decision.Sources) == 0 {
		return false, nil
	}
	user := "user:" + decision.UserID.String()
	for _, source := range decision.Sources {
		key := store.RoleObjectKey(decision.Platform, source.RoleCode, source.ScopeType, source.ScopeID)
		ok, err := s.openfga.Check(ctx, user, "assignee", "role:"+key)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

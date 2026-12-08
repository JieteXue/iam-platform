package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/model"
)

func (s *Server) decide(ctx context.Context, req model.CheckRequest) (model.Decision, error) {
	useCache := s.cacheEnabled
	var key string
	if useCache {
		version, err := s.store.AuthzVersion(ctx)
		if err != nil {
			log.Printf("authz cache version lookup failed: %v", err)
			useCache = false
		} else {
			key = fmt.Sprintf("iam:authz:v%d:%s:%s:%s:%s:%s",
				version, req.UserID, req.Platform, req.Resource.Type, req.Resource.ID, req.Action)
			data, hit, err := s.cache.Get(ctx, key)
			if err != nil {
				metrics.IncCache("error")
				useCache = false
			} else if hit {
				var decision model.Decision
				if err := json.Unmarshal(data, &decision); err == nil {
					metrics.IncCache("hit")
					return decision, nil
				}
				metrics.IncCache("error")
			} else {
				metrics.IncCache("miss")
			}
		}
	}

	decision, err := s.store.Check(ctx, req)
	if err != nil {
		return decision, err
	}
	decision, err = s.applyAuthzEngine(ctx, decision)
	if err != nil {
		return decision, err
	}
	if useCache {
		if data, err := json.Marshal(decision); err == nil {
			if err := s.cache.Set(ctx, key, data, s.cacheTTL); err != nil {
				metrics.IncCache("error")
			}
		}
	}
	return decision, nil
}

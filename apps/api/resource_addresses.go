package main

import (
	"encoding/json"
	"net/http"

	"connectrpc.com/connect"
	"go.uber.org/zap"

	"hasir/api/internal/organization"
	"hasir/api/internal/registry"
	"hasir/api/pkg/authentication"
	"hasir/api/pkg/authorization"
)

func registerResourceAddressRoutes(
	mux *http.ServeMux,
	organizations organization.Repository,
	repositories registry.Repository,
	members authorization.MemberRoleChecker,
	jwtSecret []byte,
) {
	type resourceIDs struct {
		OrganizationID string `json:"organizationId"`
		RepositoryID   string `json:"repositoryId,omitempty"`
	}
	resolve := func(lookup func(*http.Request) (resourceIDs, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			_, userID, err := authentication.ParseBearerHeader(r.Header.Get("Authorization"), jwtSecret)
			if err != nil {
				http.Error(w, "Authentication required", http.StatusUnauthorized)
				return
			}
			ids, err := lookup(r)
			if err != nil {
				if connect.CodeOf(err) == connect.CodeNotFound {
					http.NotFound(w, r)
					return
				}
				zap.L().Error("resource address lookup failed", zap.Error(err))
				http.Error(w, "Internal server error", http.StatusInternalServerError)
				return
			}
			if err := authorization.IsUserMember(r.Context(), members, ids.OrganizationID, userID); err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(ids); err != nil {
				zap.L().Warn("failed to write resource address", zap.Error(err))
			}
		}
	}

	mux.HandleFunc("GET /resource-addresses/organizations/{organization}", resolve(func(r *http.Request) (resourceIDs, error) {
		org, err := organizations.GetOrganizationBySlug(r.Context(), r.PathValue("organization"))
		if err != nil {
			return resourceIDs{}, err
		}
		return resourceIDs{OrganizationID: org.Id}, nil
	}))
	mux.HandleFunc("GET /resource-addresses/repositories/{organization}/{repository}", resolve(func(r *http.Request) (resourceIDs, error) {
		repo, err := repositories.GetRepositoryBySlug(r.Context(), r.PathValue("organization"), r.PathValue("repository"))
		if err != nil {
			return resourceIDs{}, err
		}
		return resourceIDs{OrganizationID: repo.OrganizationId, RepositoryID: repo.Id}, nil
	}))
}

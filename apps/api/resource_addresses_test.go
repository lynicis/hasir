package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hasir/api/internal/organization"
	"hasir/api/internal/registry"
	"hasir/api/pkg/authorization"
	postgresOrganization "hasir/api/pkg/postgres/organization"
	postgresRegistry "hasir/api/pkg/postgres/registry"
	"hasir/api/pkg/proto"
)

func TestResourceAddressRoutes(t *testing.T) {
	ctx := t.Context()
	pool := setupResourceAddressPool(t)
	owner, outsider := uuid.NewString(), uuid.NewString()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, username, email, password)
		VALUES ($1, 'owner', 'owner@example.com', ''), ($2, 'outsider', 'outsider@example.com', '')`, owner, outsider)
	require.NoError(t, err)
	orgRepo := postgresOrganization.NewOrganizationRepositoryWithPool(pool, nil)
	repoRepo := postgresRegistry.NewPgRepositoryWithPool(pool, nil)

	makeOrg := func(name string) string {
		t.Helper()
		id := uuid.NewString()
		require.NoError(t, orgRepo.CreateOrganization(ctx, &organization.OrganizationDTO{
			Id: id, Name: name, CreatedBy: owner, Visibility: proto.VisibilityPrivate,
		}))
		require.NoError(t, orgRepo.AddMember(ctx, &organization.OrganizationMemberDTO{
			Id: uuid.NewString(), OrganizationId: id, UserId: owner, Role: organization.MemberRoleOwner, JoinedAt: time.Now(),
		}))
		return id
	}
	makeRepo := func(parent, name string) string {
		t.Helper()
		id := uuid.NewString()
		require.NoError(t, repoRepo.CreateRepository(ctx, &registry.RepositoryDTO{
			Id: id, Name: name, OrganizationId: parent, CreatedBy: owner, Visibility: proto.VisibilityPrivate, Path: "repos/" + id,
		}))
		return id
	}
	acme := makeOrg("Acme")
	makeOrg("Other")
	archived := makeOrg("Archived")
	payments := makeRepo(acme, "Payments")
	retired := makeRepo(acme, "Retired")
	makeRepo(archived, "Payments")
	require.NoError(t, repoRepo.DeleteRepository(ctx, retired))
	require.NoError(t, orgRepo.DeleteOrganization(ctx, archived))

	secret := []byte(uuid.NewString())
	member := resourceAddressBearer(t, secret, owner, time.Now().Add(time.Minute))
	nonMember := resourceAddressBearer(t, secret, outsider, time.Now().Add(time.Minute))
	expired := resourceAddressBearer(t, secret, owner, time.Now().Add(-time.Minute))
	mux := http.NewServeMux()
	registerResourceAddressRoutes(mux, orgRepo, repoRepo, authorization.NewOrgRepositoryAdapter(orgRepo), secret)

	get := func(path, bearer string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/resource-addresses/"+path, nil)
		if bearer != "" {
			req.Header.Set("Authorization", bearer)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		return response
	}
	for _, tc := range []struct {
		path string
		ids  map[string]string
	}{
		{"organizations/acme", map[string]string{"organizationId": acme}},
		{"repositories/acme/payments", map[string]string{"organizationId": acme, "repositoryId": payments}},
	} {
		response := get(tc.path, member)
		require.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		var actual map[string]string
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &actual))
		assert.Equal(t, tc.ids, actual)
		for _, bearer := range []string{"", expired} {
			assert.Equal(t, http.StatusUnauthorized, get(tc.path, bearer).Code)
		}
	}

	missing := get("repositories/acme/missing", member)
	require.Equal(t, http.StatusNotFound, missing.Code)
	for _, tc := range []struct{ path, bearer string }{
		{"organizations/missing", member},
		{"organizations/archived", member},
		{"organizations/acme", nonMember},
		{"repositories/other/payments", member},
		{"repositories/acme/retired", member},
		{"repositories/archived/payments", member},
		{"repositories/acme/payments", nonMember},
	} {
		response := get(tc.path, tc.bearer)
		assert.Equal(t, missing.Code, response.Code, tc.path)
		assert.Equal(t, missing.Body.String(), response.Body.String(), tc.path)
	}
}

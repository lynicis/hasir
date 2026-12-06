package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/go-git/go-git/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hasir/api/internal/organization"
	"hasir/api/internal/registry"
	"hasir/api/pkg/authentication"
	"hasir/api/pkg/authorization"
	"hasir/api/pkg/idempotency"
	postgresIdempotency "hasir/api/pkg/postgres/idempotency"
	postgresOrganization "hasir/api/pkg/postgres/organization"
	postgresRegistry "hasir/api/pkg/postgres/registry"
	"hasir/api/pkg/proto"
	organizationv1 "hasir/proto/gen/go/organization/v1"
	"hasir/proto/gen/go/organization/v1/organizationv1connect"
	registryv1 "hasir/proto/gen/go/registry/v1"
	"hasir/proto/gen/go/registry/v1/registryv1connect"
	"hasir/proto/gen/go/shared"
)

func resourceAddressBearer(t *testing.T, secret []byte, userID string, expiresAt time.Time) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: userID, ExpiresAt: jwt.NewNumericDate(expiresAt),
	})
	signed, err := token.SignedString(secret)
	require.NoError(t, err)
	return "Bearer " + signed
}

func setupResourceAddressPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	container := setupPostgresContainer(t)
	t.Cleanup(func() { require.NoError(t, container.Terminate(context.Background())) })
	connString, err := container.ConnectionString(ctx)
	require.NoError(t, err)
	m := setupMigration(t, connString)
	t.Cleanup(func() { _, _ = m.Close() })
	require.NoError(t, m.Up())
	pool, err := pgxpool.New(ctx, connString)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func TestResourceAddressIdempotency(t *testing.T) {
	ctx := t.Context()
	pool := setupResourceAddressPool(t)

	ownerID := uuid.NewString()
	_, err := pool.Exec(ctx, `INSERT INTO users (id, username, email, password) VALUES ($1, 'owner', 'owner@example.com', '')`, ownerID)
	require.NoError(t, err)
	orgRepo := postgresOrganization.NewOrganizationRepositoryWithPool(pool, nil)
	repoRepo := postgresRegistry.NewPgRepositoryWithPool(pool, nil)
	countRows := func(query string) int {
		t.Helper()
		var count int
		require.NoError(t, pool.QueryRow(ctx, query).Scan(&count))
		return count
	}

	require.NoError(t, orgRepo.CreateOrganization(ctx, &organization.OrganizationDTO{
		Id: uuid.NewString(), Name: "Acme", CreatedBy: ownerID, Visibility: proto.VisibilityPrivate,
	}))
	org := &organization.OrganizationDTO{
		Id: uuid.NewString(), Name: "ACME!", CreatedBy: ownerID, Visibility: proto.VisibilityPrivate,
	}
	require.NoError(t, orgRepo.CreateOrganization(ctx, org))
	orgAssigned, err := orgRepo.GetOrganizationById(ctx, org.Id)
	require.NoError(t, err)
	require.Equal(t, "acme--2", orgAssigned.Slug)
	organizationCount := countRows("SELECT count(*) FROM organizations")
	require.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(orgRepo.CreateOrganization(ctx, org)))
	orgReplayed, err := orgRepo.GetOrganizationById(ctx, org.Id)
	require.NoError(t, err)
	assert.Equal(t, orgAssigned, orgReplayed)
	assert.Equal(t, organizationCount, countRows("SELECT count(*) FROM organizations"))
	require.NoError(t, orgRepo.AddMember(ctx, &organization.OrganizationMemberDTO{
		Id: uuid.NewString(), OrganizationId: org.Id, UserId: ownerID, Role: organization.MemberRoleOwner, JoinedAt: time.Now(),
	}))

	storage := t.TempDir()
	createRepo := func() *registry.RepositoryDTO {
		t.Helper()
		id := uuid.NewString()
		path := filepath.Join(storage, id)
		_, err := git.PlainInit(path, true)
		require.NoError(t, err)
		repo := &registry.RepositoryDTO{
			Id: id, Name: "Payments", Path: path, OrganizationId: org.Id, CreatedBy: ownerID, Visibility: proto.VisibilityPrivate,
		}
		require.NoError(t, repoRepo.CreateRepository(ctx, repo))
		return repo
	}
	createRepo()
	repo := createRepo()
	repoAssigned, err := repoRepo.GetRepositoryById(ctx, repo.Id)
	require.NoError(t, err)
	require.Equal(t, "payments--2", repoAssigned.Slug)
	require.Equal(t, filepath.Join(storage, repo.Id), repoAssigned.Path)
	headPath := filepath.Join(repoAssigned.Path, "HEAD")
	head, err := os.ReadFile(headPath)
	require.NoError(t, err)
	repositoryCount := countRows("SELECT count(*) FROM repositories")
	assertStorage := func() {
		t.Helper()
		entries, err := os.ReadDir(storage)
		require.NoError(t, err)
		assert.Len(t, entries, repositoryCount)
		currentHead, err := os.ReadFile(headPath)
		require.NoError(t, err)
		assert.Equal(t, head, currentHead)
	}
	require.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(repoRepo.CreateRepository(ctx, repo)))
	repoReplayed, err := repoRepo.GetRepositoryById(ctx, repo.Id)
	require.NoError(t, err)
	assert.Equal(t, repoAssigned, repoReplayed)
	assert.Equal(t, repositoryCount, countRows("SELECT count(*) FROM repositories"))
	assertStorage()

	secret := []byte(uuid.NewString())
	bearer := resourceAddressBearer(t, secret, ownerID, time.Now().Add(time.Minute))
	interceptors := []connect.Interceptor{
		idempotency.NewIdempotencyInterceptor(postgresIdempotency.NewIdempotencyRepositoryWithPool(pool, nil)).Interceptor(),
		authentication.NewAuthInterceptor(secret).Interceptor(),
	}
	registryService := registry.NewService(repoRepo, authorization.NewOrgRepositoryAdapter(orgRepo), nil, nil)
	organizationService := organization.NewService(orgRepo, nil, registryService, nil, nil)
	mux := http.NewServeMux()
	path, handler := organization.NewHandler(organizationService, orgRepo, repoRepo, interceptors...).RegisterRoutes()
	mux.Handle(path, handler)
	path, handler = registry.NewHandler(registryService, repoRepo, interceptors...).RegisterRoutes()
	mux.Handle(path, handler)
	server := httptest.NewServer(mux)
	defer server.Close()

	orgClient := organizationv1connect.NewOrganizationServiceClient(server.Client(), server.URL)
	orgKey := uuid.NewString()
	updateOrg := func() error {
		req := connect.NewRequest(&organizationv1.UpdateOrganizationRequest{
			Id: org.Id, Name: "Renamed organization", Visibility: shared.Visibility_VISIBILITY_PUBLIC,
		})
		req.Header().Set("Authorization", bearer)
		req.Header().Set(idempotency.HeaderKey, orgKey)
		_, err := orgClient.UpdateOrganization(ctx, req)
		return err
	}
	require.NoError(t, updateOrg())
	orgUpdated, err := orgRepo.GetOrganizationById(ctx, org.Id)
	require.NoError(t, err)
	assert.Equal(t, "Renamed organization", orgUpdated.Name)
	assert.Equal(t, orgAssigned.Slug, orgUpdated.Slug)
	require.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(updateOrg()))
	orgReplayed, err = orgRepo.GetOrganizationById(ctx, org.Id)
	require.NoError(t, err)
	assert.Equal(t, orgUpdated, orgReplayed)
	assert.Equal(t, organizationCount, countRows("SELECT count(*) FROM organizations"))

	repoClient := registryv1connect.NewRegistryServiceClient(server.Client(), server.URL)
	repoKey := uuid.NewString()
	updateRepo := func() error {
		req := connect.NewRequest(&registryv1.UpdateRepositoryRequest{
			Id: repo.Id, Name: "Renamed repository", Visibility: shared.Visibility_VISIBILITY_PUBLIC, ManagedByBuf: true,
		})
		req.Header().Set("Authorization", bearer)
		req.Header().Set(idempotency.HeaderKey, repoKey)
		_, err := repoClient.UpdateRepository(ctx, req)
		return err
	}
	require.NoError(t, updateRepo())
	repoUpdated, err := repoRepo.GetRepositoryById(ctx, repo.Id)
	require.NoError(t, err)
	assert.Equal(t, "Renamed repository", repoUpdated.Name)
	assert.Equal(t, repoAssigned.Slug, repoUpdated.Slug)
	assert.Equal(t, repoAssigned.Path, repoUpdated.Path)
	require.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(updateRepo()))
	repoReplayed, err = repoRepo.GetRepositoryById(ctx, repo.Id)
	require.NoError(t, err)
	assert.Equal(t, repoUpdated, repoReplayed)
	assert.Equal(t, repositoryCount, countRows("SELECT count(*) FROM repositories"))
	assertStorage()
}

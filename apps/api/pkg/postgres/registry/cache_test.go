package registry

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"hasir/api/internal/registry"
	"hasir/api/pkg/authentication"
	"hasir/api/pkg/authorization"
	"hasir/api/pkg/config"
	"hasir/api/pkg/sdkgenerator"
	registryv1 "hasir/proto/gen/go/registry/v1"
)

func setupCacheRepository(t *testing.T) *PgRepository {
	t.Helper()
	repo := setupMigratedRegistry(t, "000022_create_repository_cached_packages_table.up.sql")
	_, err := repo.GetConnectionPool().Exec(t.Context(), `INSERT INTO repositories
		(id, name, slug, organization_id, path, created_by, managed_by_buf, created_at, updated_at) VALUES
		('a','A','a','org','/a','owner',true,NOW(),NOW()),
		('b','B','b','org','/b','owner',true,NOW(),NOW()),
		('c','C','c','other','/c','owner',true,NOW(),NOW())`)
	require.NoError(t, err)
	return repo
}

func TestCachedPackageIdempotency(t *testing.T) {
	repo := setupCacheRepository(t)
	ctx := context.WithValue(t.Context(), authentication.UserIDKey, "owner")
	roles := authorization.NewMockMemberRoleChecker(gomock.NewController(t))
	roles.EXPECT().GetMemberRole(gomock.Any(), "org", "owner").Return(authorization.MemberRoleOwner, nil).Times(6)
	dir := t.TempDir()
	buf := filepath.Join(dir, "buf")
	// Serve two deterministic BSR snapshots to the real command runner and digest verifier.
	require.NoError(t, os.WriteFile(buf, []byte(`#!/bin/sh
set -eu
case "$*" in
  "dep update") cp "$BUF_CACHE_DIR/snapshot" buf.lock ;;
  "dep graph --format json") echo '[]' ;;
  *) exit 1 ;;
esac
`), 0o700))
	svc := registry.NewService(repo, roles, nil, &config.Config{SdkGeneration: config.SdkGenerationConfig{
		CachePath: dir, BufBinaryPath: buf,
	}})
	const name = "buf.build/example/leaf"
	setRevision := func(commit, digest, content string) {
		t.Helper()
		base := filepath.Join(dir, "org", "v3", "modules", "b5", name, commit)
		require.NoError(t, os.MkdirAll(filepath.Join(base, "files"), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(base, "module.yaml"), []byte("version: v1\nfiles_dir: files\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(base, "files", "example.proto"), []byte(content), 0o600))
		lock := "version: v2\ndeps:\n  - name: " + name + "\n    commit: " + commit + "\n    digest: b5:" + digest + "\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "org", "snapshot"), []byte(lock), 0o600))
	}
	snapshot := func() string {
		t.Helper()
		var rows string
		err := repo.connectionPool.QueryRow(ctx, `SELECT json_agg(c ORDER BY id)::text FROM repository_cached_packages c`).Scan(&rows)
		require.NoError(t, err)
		return rows
	}
	sibling, err := repo.UpsertCachedPackage(ctx, registry.CachedPackageDTO{
		RepositoryId: "b", Source: "manual", Status: "cached",
		CachedModule: sdkgenerator.CachedModule{ModuleName: name, Commit: "sibling", Digest: "b5:sibling"},
	})
	require.NoError(t, err)
	initial := snapshot()
	setRevision("123456789012345678901234567890ab", "c991eb29a70ac9c3a998bcc0df1d9512640002360ee45ed0b9208f6d41735985463242addd44aa290ca90780f4319bb8249373d1e3f79982d8dbc614e0685157", "syntax = \"proto3\";\n")
	add := &registryv1.CacheRepositoryPackageRequest{RepositoryId: "a", ModuleName: name}
	first, err := svc.CacheRepositoryPackage(ctx, add)
	require.NoError(t, err)
	require.NotEqual(t, sibling.Id, first.Id)
	afterAdd := snapshot()
	repeated, err := svc.CacheRepositoryPackage(ctx, add)
	require.NoError(t, err)
	require.Equal(t, first.Id, repeated.Id)
	require.Equal(t, afterAdd, snapshot())

	setRevision("223456789012345678901234567890ab", "77461400a11547e2161c636a12d71bfb327be371faadc7572d2a296dc80bde023e3f733085cfc4dbb4d4055cae7293745ec73ff0310bf28cd4ae507d2c638b53", "syntax = \"proto3\";\nmessage Item {}\n")
	refresh := &registryv1.RefreshRepositoryCachedPackageRequest{RepositoryId: "a", PackageId: first.Id}
	next, err := svc.RefreshRepositoryCachedPackage(ctx, refresh)
	require.NoError(t, err)
	require.Equal(t, first.Id, next.Id)
	require.NotEqual(t, first.Commit, next.Commit)
	require.NotEqual(t, first.Digest, next.Digest)
	require.True(t, next.LastSyncedAt.AsTime().After(first.LastSyncedAt.AsTime()))
	afterRefresh := snapshot()
	_, err = svc.RefreshRepositoryCachedPackage(ctx, refresh)
	require.NoError(t, err)
	require.Equal(t, afterRefresh, snapshot())

	remove := &registryv1.DeleteRepositoryCachedPackageRequest{RepositoryId: "a", PackageId: first.Id}
	for range 2 {
		require.NoError(t, svc.DeleteRepositoryCachedPackage(ctx, remove))
		require.Equal(t, initial, snapshot())
	}
}

func TestPgRepository_CachedPackages(t *testing.T) {
	repo := setupCacheRepository(t)
	ctx := t.Context()
	now := time.Now().Truncate(time.Microsecond)
	p := registry.CachedPackageDTO{RepositoryId: "a", Source: "manual", Status: "cached", LastSyncedAt: &now,
		CachedModule:   sdkgenerator.CachedModule{ModuleName: "buf.build/example/test", Commit: "first", Digest: "b5:first"},
		TransitiveDeps: []sdkgenerator.CachedModule{{ModuleName: "buf.build/example/dep", Commit: "dep", Digest: "b5:dep"}}}
	first, err := repo.UpsertCachedPackage(ctx, p)
	require.NoError(t, err)
	require.NotEmpty(t, first.Id)
	assert.Equal(t, p.TransitiveDeps, first.TransitiveDeps)
	assert.True(t, first.LastSyncedAt.Equal(now))
	p.Commit, p.Digest = "second", "b5:second"
	updated, err := repo.UpsertCachedPackage(ctx, p)
	require.NoError(t, err)
	assert.Equal(t, first.Id, updated.Id)
	assert.Equal(t, "second", updated.Commit)
	checkSeed := func(org, id string, want *registry.CachedPackageDTO) {
		t.Helper()
		seed, err := repo.FindOrgSeedPackage(ctx, org, id, p.ModuleName, "")
		require.NoError(t, err)
		assert.Equal(t, want, seed)
	}
	checkSeed("org", "b", updated)
	checkSeed("org", "a", nil)
	checkSeed("other", "c", nil)
	checkSeed("org", "c", nil)
	p.Ref, p.TransitiveDeps = "main", nil
	otherRef, err := repo.UpsertCachedPackage(ctx, p)
	require.NoError(t, err)
	assert.NotEqual(t, first.Id, otherRef.Id)
	assert.Empty(t, otherRef.TransitiveDeps)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = repo.ListCachedPackages(canceled, "a")
	require.ErrorIs(t, err, context.Canceled)
	_, err = repo.GetCachedPackageById(canceled, "a", first.Id)
	require.ErrorIs(t, err, context.Canceled)
	rows, err := repo.ListCachedPackages(ctx, "a")
	require.NoError(t, err)
	assert.Equal(t, []registry.CachedPackageDTO{*updated, *otherRef}, rows)
	require.NoError(t, repo.DeleteCachedPackage(ctx, "b", updated.Id))
	absent, err := repo.GetCachedPackageById(ctx, "b", updated.Id)
	require.NoError(t, err)
	assert.Nil(t, absent)
	loaded, err := repo.GetCachedPackageById(ctx, "a", updated.Id)
	require.NoError(t, err)
	assert.Equal(t, updated, loaded)
	updated.Status = "failed"
	_, err = repo.UpsertCachedPackage(ctx, *updated)
	require.NoError(t, err)
	checkSeed("org", "b", nil)
	require.NoError(t, repo.DeleteCachedPackage(ctx, "a", updated.Id))
	rows, err = repo.ListCachedPackages(ctx, "a")
	require.NoError(t, err)
	assert.Equal(t, []registry.CachedPackageDTO{*otherRef}, rows)
	require.NoError(t, repo.DeleteRepository(ctx, "a"))
	seed, err := repo.FindOrgSeedPackage(ctx, "org", "b", p.ModuleName, "main")
	require.NoError(t, err)
	assert.Nil(t, seed)
}

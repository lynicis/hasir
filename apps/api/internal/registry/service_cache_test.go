package registry

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"hasir/api/pkg/authorization"
	"hasir/api/pkg/config"
	"hasir/api/pkg/sdkgenerator"
	registryv1 "hasir/proto/gen/go/registry/v1"
)

func TestServiceCachedPackages(t *testing.T) {
	ctx := testAuthInterceptor("user")
	list := &registryv1.GetRepositoryCachedPackagesRequest{RepositoryId: "r"}
	add := &registryv1.CacheRepositoryPackageRequest{RepositoryId: "r", ModuleName: "buf.build/example/test"}
	refresh := &registryv1.RefreshRepositoryCachedPackageRequest{RepositoryId: "r", PackageId: "pkg"}
	remove := &registryv1.DeleteRepositoryCachedPackageRequest{RepositoryId: "r", PackageId: "pkg"}
	newService := func(t *testing.T, role string, managed bool, calls int) (*service, *MockRepository) {
		t.Helper()
		ctrl := gomock.NewController(t)
		repo, members := NewMockRepository(ctrl), authorization.NewMockMemberRoleChecker(ctrl)
		repo.EXPECT().GetRepositoryById(ctx, "r").Return(&RepositoryDTO{Id: "r", OrganizationId: "org", ManagedByBuf: managed}, nil).Times(calls)
		var membershipErr error
		if role == "" {
			membershipErr = authorization.ErrMemberNotFound
		}
		members.EXPECT().GetMemberRole(ctx, "org", "user").Return(role, membershipErr).Times(calls)
		cfg := &config.Config{SdkGeneration: config.SdkGenerationConfig{CachePath: t.TempDir(), BufBinaryPath: filepath.Join(t.TempDir(), "missing")}}
		return NewService(repo, members, nil, cfg).(*service), repo
	}
	t.Run("member reads pins and dependencies", func(t *testing.T) {
		svc, repo := newService(t, "reader", true, 1)
		now := time.Now().UTC()
		row := CachedPackageDTO{Id: "pkg", RepositoryId: "r", Ref: "main", Source: "seeded", Status: "cached", LastSyncedAt: &now,
			CachedModule:   sdkgenerator.CachedModule{ModuleName: add.ModuleName, Commit: "head", Digest: "digest"},
			TransitiveDeps: []sdkgenerator.CachedModule{{ModuleName: "child", Commit: "pin", Digest: "hash"}}}
		repo.EXPECT().ListCachedPackages(ctx, "r").Return([]CachedPackageDTO{row}, nil)
		resp, err := svc.GetRepositoryCachedPackages(ctx, list)
		require.NoError(t, err)
		require.Len(t, resp.Packages, 1)
		p := resp.Packages[0]
		assert.Equal(t, row.ModuleName, p.ModuleName)
		assert.Equal(t, row.Ref, p.Ref)
		assert.Equal(t, registryv1.CachedPackageSource_CACHED_PACKAGE_SOURCE_SEEDED, p.Source)
		assert.Equal(t, registryv1.CachedPackageStatus_CACHED_PACKAGE_STATUS_CACHED, p.Status)
		assert.Equal(t, now, p.LastSyncedAt.AsTime())
		require.Len(t, p.TransitiveDeps, 1)
		assert.Equal(t, "child", p.TransitiveDeps[0].Name)
	})
	t.Run("non-member and anonymous reads rejected", func(t *testing.T) {
		svc, _ := newService(t, "", true, 1)
		_, err := svc.GetRepositoryCachedPackages(ctx, list)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		_, err = svc.GetRepositoryCachedPackages(t.Context(), list)
		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
		_, err = svc.CacheRepositoryPackage(t.Context(), add)
		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	})
	for _, role := range []string{"reader", "author", "owner"} {
		t.Run("mutation denied for "+role, func(t *testing.T) {
			svc, _ := newService(t, role, role != "owner", 3)
			code := connect.CodePermissionDenied
			if role == "owner" {
				code = connect.CodeFailedPrecondition
			}
			_, err := svc.CacheRepositoryPackage(ctx, add)
			assert.Equal(t, code, connect.CodeOf(err))
			_, err = svc.RefreshRepositoryCachedPackage(ctx, refresh)
			assert.Equal(t, code, connect.CodeOf(err))
			assert.Equal(t, code, connect.CodeOf(svc.DeleteRepositoryCachedPackage(ctx, remove)))
		})
	}
	t.Run("missing repository fails before owner lookup", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := NewMockRepository(ctrl)
		svc := NewService(repo, authorization.NewMockMemberRoleChecker(ctrl), nil, nil)
		repo.EXPECT().GetRepositoryById(ctx, "r").Return(nil, ErrRepositoryNotFound)
		_, err := svc.CacheRepositoryPackage(ctx, add)
		require.ErrorIs(t, err, ErrRepositoryNotFound)
	})
	t.Run("owner scoped mutation and private failures", func(t *testing.T) {
		svc, repo := newService(t, "owner", true, 8)
		repo.EXPECT().DeleteCachedPackage(ctx, "r", "pkg").Return(nil)
		require.NoError(t, svc.DeleteRepositoryCachedPackage(ctx, remove))
		repo.EXPECT().GetCachedPackageById(ctx, "r", "pkg").Return(nil, nil)
		_, err := svc.RefreshRepositoryCachedPackage(ctx, refresh)
		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
		_, err = svc.CacheRepositoryPackage(ctx, add)
		assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
		assert.NotContains(t, err.Error(), svc.cfg.SdkGeneration.BufBinaryPath)
		svc.cfg.SdkGeneration.OfflineMode = true
		_, err = svc.CacheRepositoryPackage(ctx, add)
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		repo.EXPECT().GetCachedPackageById(ctx, "r", "pkg").Return(&CachedPackageDTO{CachedModule: sdkgenerator.CachedModule{ModuleName: add.ModuleName}}, nil)
		_, err = svc.RefreshRepositoryCachedPackage(ctx, refresh)
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		failure := errors.New("private backend failure")
		repo.EXPECT().DeleteCachedPackage(ctx, "r", "pkg").Return(failure)
		assert.Equal(t, connect.CodeInternal, connect.CodeOf(svc.DeleteRepositoryCachedPackage(ctx, remove)))
		repo.EXPECT().ListCachedPackages(ctx, "r").Return(nil, failure)
		_, err = svc.GetRepositoryCachedPackages(ctx, list)
		assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
		repo.EXPECT().GetCachedPackageById(ctx, "r", "pkg").Return(nil, failure)
		_, err = svc.RefreshRepositoryCachedPackage(ctx, refresh)
		assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	})
}

func TestOfflineJsSDKFromSibling(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	base := t.TempDir()
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, name := range []string{"protoc-gen-js", "protoc-gen-doc"} {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("verified"), 0o700))
	}
	checksums := filepath.Join(bin, "manifest.json")
	manifest := fmt.Sprintf(`{"protoc-gen-js":{"sha256":"%[1]x"},"protoc-gen-doc":{"sha256":"%[1]x"}}`, sha256.Sum256([]byte("verified")))
	require.NoError(t, os.WriteFile(checksums, []byte(manifest), 0o600))
	cfg := &config.Config{SdkGeneration: config.SdkGenerationConfig{
		OfflineMode: true, OutputPath: t.TempDir(), CachePath: t.TempDir(), PluginChecksumsPath: checksums,
	}}
	svc := NewService(repo, nil, nil, cfg).(*service)
	svc.rootPath = base
	runner := sdkgenerator.NewMockCommandRunner()
	svc.bufCache = sdkgenerator.NewBufCache(repo, runner, cfg.SdkGeneration)
	const module = "buf.build/example/leaf"
	pin := sdkgenerator.CachedModule{ModuleName: module, Commit: "123456789012345678901234567890ab",
		Digest: "b5:c991eb29a70ac9c3a998bcc0df1d9512640002360ee45ed0b9208f6d41735985463242addd44aa290ca90780f4319bb8249373d1e3f79982d8dbc614e0685157"}
	cacheDir := filepath.Join(cfg.SdkGeneration.CachePath, "org", "v3", "modules", "b5", module, pin.Commit)
	require.NoError(t, os.MkdirAll(filepath.Join(cacheDir, "files"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(cacheDir, "module.yaml"), []byte("version: v1\nfiles_dir: files\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(cacheDir, "files", "example.proto"), []byte("syntax = \"proto3\";\n"), 0o600))
	dir := filepath.Join(base, "new")
	require.NoError(t, os.Mkdir(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "buf.yaml"), []byte("version: v2\ndeps:\n  - "+module+"\n"), 0o600))
	commit := initGitRepoWithProtoFile(t, dir)
	out := filepath.Join(svc.sdkPath, "org", "new", commit)
	repo.EXPECT().GetRepositoryById(gomock.Any(), "new").Return(&RepositoryDTO{Id: "new", OrganizationId: "org", ManagedByBuf: true}, nil)
	sibling := CachedPackageDTO{Id: "other", RepositoryId: "old", Source: "manual", CachedModule: pin, Status: "cached"}
	seed := sibling
	seed.Id, seed.RepositoryId, seed.Source = "", "new", "seeded"
	gomock.InOrder(
		repo.EXPECT().ListCachedPackages(gomock.Any(), "new").Return(nil, nil),
		repo.EXPECT().FindOrgSeedPackage(gomock.Any(), "org", "new", module, "").Return(&sibling, nil),
		repo.EXPECT().UpsertCachedPackage(gomock.Any(), seed).Return(&seed, nil),
		repo.EXPECT().ListCachedPackages(gomock.Any(), "new").Return([]CachedPackageDTO{seed}, nil),
	)
	runner.RunFunc = func(_ context.Context, name string, args []string, work string) ([]byte, error) {
		require.Equal(t, "buf", name)
		if args[0] == "dep" {
			require.Equal(t, "graph", args[1])
			return []byte(`[]`), nil
		}
		require.FileExists(t, filepath.Join(work, "buf.lock"))
		template, err := os.ReadFile(args[2])
		require.NoError(t, err)
		assert.NotContains(t, string(template), "remote:")
		if len(runner.Calls) == 1 {
			return nil, os.WriteFile(filepath.Join(out, "js-protobuf", "user.js"), []byte("export {};"), 0o600)
		}
		return nil, os.WriteFile(filepath.Join(out, "docs", "index.md"), []byte("# Docs"), 0o600)
	}
	require.NoError(t, svc.GenerateSDK(t.Context(), "new", commit, SdkJsProtobuf))
	require.FileExists(t, filepath.Join(out, "docs", "index.md"))
	data, err := svc.commandRunner().Run(t.Context(), "git", []string{"show", "refs/tags/" + commit + ":user.js"}, filepath.Join(out, "js-protobuf"))
	require.NoError(t, err)
	assert.Equal(t, "export {};", string(data))
}

func TestOfflineDependencyCommands(t *testing.T) {
	bin, dir := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	cfg := &config.Config{SdkGeneration: config.SdkGenerationConfig{OfflineMode: true, NpmCachePath: filepath.Join(bin, "npm-cache"), GoModCachePath: filepath.Join(bin, "go-cache")}}
	svc := NewService(nil, nil, nil, cfg).(*service)
	// No imports present: must not invoke any external tool.
	require.NoError(t, svc.installJsDependencies(t.Context(), dir))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "service.ts"), []byte(`import { proto3 } from "@bufbuild/protobuf";`), 0o600))
	for name, script := range map[string]string{
		"go": `test "$GOPROXY:$GOSUMDB:$GOTOOLCHAIN:$GOMODCACHE" = "off:off:local:$PATH/go-cache" || exit 1
printf '%s\n' "$*" >> go-commands`,
		"pnpm": `test "$pnpm_config_store_dir:$pnpm_config_cache_dir:$pnpm_config_offline" = "$PATH/npm-cache/store:$PATH/npm-cache/cache:true" || exit 1
printf '%s' "$*" > pnpm-commands`,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700))
	}
	for _, sdk := range []SDK{SdkGoProtobuf, SdkJsBufbuildEs, SdkRustGrpc} {
		require.NoError(t, svc.installSdkDependencies(t.Context(), dir, sdk, "org", "repo", "commit"))
	}
	goCommands, err := os.ReadFile(filepath.Join(dir, "go-commands"))
	require.NoError(t, err)
	assert.Equal(t, "mod init localhost/sdk/org/repo/commit/go-protobuf\nmod tidy\n", string(goCommands))
	pnpmCommands, err := os.ReadFile(filepath.Join(dir, "pnpm-commands"))
	require.NoError(t, err)
	assert.Equal(t, "add --offline --ignore-scripts @bufbuild/protobuf", string(pnpmCommands))
	runner := sdkgenerator.NewMockCommandRunner()
	runner.RunCombinedFunc = func(ctx context.Context, name string, args []string, dir string) ([]byte, error) {
		deadline, ok := ctx.Deadline()
		assert.True(t, ok)
		assert.LessOrEqual(t, time.Until(deadline), 30*time.Second)
		return nil, nil
	}
	svc.runner = runner
	require.NoError(t, svc.installJsDependencies(context.Background(), dir))
	require.Len(t, runner.Calls, 1)
	assert.Equal(t, "pnpm", filepath.Base(runner.Calls[0].Name))
}

package registry

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"hasir/api/pkg/config"
	"hasir/api/pkg/sdkgenerator"
)

func TestServiceFailedSdkCheckout(t *testing.T) {
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().GetRepositoryById(gomock.Any(), "repo").Return(&RepositoryDTO{OrganizationId: "org", ManagedByBuf: true}, nil)
	svc := NewService(repo, nil, nil, nil).(*service)
	runner := sdkgenerator.NewMockCommandRunner()
	svc.runner = runner
	var checkout string
	badCommit := errors.New("unknown commit")
	runner.PipeFunc = func(_ context.Context, _ string, _ []string, _, _ string, dstArgs []string, _ string) error {
		checkout = dstArgs[len(dstArgs)-1]
		require.DirExists(t, checkout)
		return badCommit
	}
	require.ErrorIs(t, svc.GenerateSDK(t.Context(), "repo", "missing", SdkGoProtobuf), badCommit)
	require.NotEmpty(t, checkout)
	assert.NoDirExists(t, checkout)
}

func TestServiceSdkPublishRetry(t *testing.T) {
	t.Parallel()
	svc := NewService(nil, nil, nil, &config.Config{SdkGeneration: config.SdkGenerationConfig{OutputPath: t.TempDir()}}).(*service)
	path := filepath.Join(svc.sdkPath, "org", "repo", "abc", "go-protobuf")
	require.NoError(t, os.MkdirAll(path, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(path, "order.pb.go"), []byte("package order\n"), 0o600))
	publish := func() string {
		t.Helper()
		require.NoError(t, svc.commitSdkToRepo(t.Context(), "org", "repo", "abc", SdkGoProtobuf))
		out, err := svc.commandRunner().Run(t.Context(), "git", []string{"rev-parse", "refs/tags/abc", "HEAD"}, path)
		require.NoError(t, err)
		return string(out)
	}
	first := publish()
	assert.Equal(t, first, publish(), "publishing unchanged SDK files must not create a second commit or move the tag")
}

func TestServiceSdkPublishFailures(t *testing.T) {
	for _, command := range []string{"init", "config", "add", "status", "commit", "tag"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			failure := errors.New("git failure")
			run := func(_ context.Context, name string, args []string, _ string) ([]byte, error) {
				require.Equal(t, "git", name)
				if args[0] == command {
					return nil, failure
				}
				return []byte("A order.pb.go"), nil
			}
			runner := sdkgenerator.NewMockCommandRunner()
			runner.RunCombinedFunc, runner.RunFunc = run, run
			svc := &service{runner: runner, sdkPath: t.TempDir(), sdkRegistry: sdkgenerator.NewRegistry(runner)}
			require.ErrorIs(t, svc.commitSdkToRepo(t.Context(), "org", "repo", "abc", SdkGoProtobuf), failure)
			assert.Equal(t, command, runner.Calls[len(runner.Calls)-1].Args[0])
		})
	}
}

func TestOfflineDependencyMiss(t *testing.T) {
	for _, tc := range []struct {
		name   string
		sdk    SDK
		failOn string
	}{
		{"cannot initialize module", SdkGoProtobuf, "init"},
		{"empty Go module cache", SdkGoProtobuf, "tidy"},
		{"empty pnpm store", SdkJsProtobuf, "add"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.sdk == SdkJsProtobuf {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "order.ts"), []byte(`import { proto3 } from "@bufbuild/protobuf";`), 0o600))
			}
			runner := sdkgenerator.NewMockCommandRunner()
			failure := errors.New("not in local cache")
			runner.RunCombinedFunc = func(ctx context.Context, name string, args []string, _ string) ([]byte, error) {
				_, bounded := ctx.Deadline()
				require.True(t, bounded)
				require.NotEqual(t, "npx", name)
				if name == "pnpm" {
					assert.Contains(t, args, "--offline")
					assert.Contains(t, args, "--ignore-scripts")
				}
				if args[0] == tc.failOn || (len(args) > 1 && args[1] == tc.failOn) {
					return nil, failure
				}
				return nil, nil
			}
			svc := &service{runner: runner, cfg: &config.Config{SdkGeneration: config.SdkGenerationConfig{OfflineMode: true}}}
			require.ErrorIs(t, svc.installSdkDependencies(t.Context(), dir, tc.sdk, "org", "repo", "abc"), failure)
		})
	}
}

func TestScanMissingJsDependencies(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "v1"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "node_modules", "ignored-pkg"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o700))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{
		"name": "sdk",
		"dependencies": { "already-installed": "^1.0.0" },
		"peerDependencies": { "@peer/dep": "^2.0.0" }
	}`), 0o600))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "v1", "user_pb.ts"), []byte(`
		// import { fake } from "commented-line-pkg";
		/* export * from "commented-block-pkg"; */
		const text = "import x from 'string-literal-pkg'; require('also-string')";
		const tmpl = `+"`from \"template-pkg\"`"+`;
		import type {
			Message,
			PartialMessage,
		} from "@bufbuild/protobuf";
		import { Timestamp } from "@bufbuild/protobuf/wkt";
		export { createClient } from "@connectrpc/connect/web";
		import "side-effect-pkg/sub/path";
		import { already } from "already-installed";
		import { peer } from "@peer/dep";
		import "./relative_pb.js";
		import "../parent_pb";
		import fs from "node:fs";
		import path from "path";
		import "#internal/helper";
		const dyn = () => import("dynamic-pkg");
		obj.require("member-call-ignored");
	`), 0o600))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "v1", "legacy_pb.js"), []byte(`
		var jspb = require('google-protobuf');
		var local = require('./other_pb.js');
		var badFlag = require('--malicious-flag');
		var urlImport = require('https://example.com/mod.js');
	`), 0o600))

	// Files inside node_modules and .git must be skipped.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "node_modules", "ignored-pkg", "index.js"), []byte(`require("from-node-modules");`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "hook.js"), []byte(`require("from-git-dir");`), 0o600))
	// Non-JS files must be skipped.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte(`import "from-readme";`), 0o600))

	missing, err := scanMissingJsDependencies(dir)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"@bufbuild/protobuf",
		"@connectrpc/connect",
		"dynamic-pkg",
		"google-protobuf",
		"side-effect-pkg",
	}, missing)
}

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
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	require.NoError(t, os.WriteFile(filepath.Join(bin, "depcheck"), []byte("#!/bin/sh\nexit 1\n"), 0o700))
	for _, tc := range []struct {
		name   string
		sdk    SDK
		failOn string
	}{
		{"cannot initialize module", SdkGoProtobuf, "init"},
		{"empty Go module cache", SdkGoProtobuf, "tidy"},
		{"empty npm cache", SdkJsProtobuf, "install"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := sdkgenerator.NewMockCommandRunner()
			failure := errors.New("not in local cache")
			runner.RunCombinedFunc = func(ctx context.Context, name string, args []string, _ string) ([]byte, error) {
				_, bounded := ctx.Deadline()
				require.True(t, bounded)
				require.NotEqual(t, "npx", name)
				if filepath.Base(name) == "depcheck" {
					return []byte(`{"missing":{"@bufbuild/protobuf":["order.ts"]}}`), nil
				}
				if name == "npm" {
					assert.Contains(t, args, "--offline")
				}
				if args[0] == tc.failOn || args[1] == tc.failOn {
					return nil, failure
				}
				return nil, nil
			}
			svc := &service{runner: runner, cfg: &config.Config{SdkGeneration: config.SdkGenerationConfig{OfflineMode: true}}}
			require.ErrorIs(t, svc.installSdkDependencies(t.Context(), t.TempDir(), tc.sdk, "org", "repo", "abc"), failure)
		})
	}
}

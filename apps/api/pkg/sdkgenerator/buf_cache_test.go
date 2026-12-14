package sdkgenerator

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"hasir/api/pkg/config"
)

// Buf 1.76 digest of example.proto containing just a proto3 syntax declaration.
var leaf = CachedModule{"buf.build/example/leaf", "123456789012345678901234567890ab", "b5:c991eb29a70ac9c3a998bcc0df1d9512640002360ee45ed0b9208f6d41735985463242addd44aa290ca90780f4319bb8249373d1e3f79982d8dbc614e0685157"}
var parent = CachedModule{"buf.build/example/parent", "223456789012345678901234567890ab", "b5:3cf3db2c358ac70af38db2dc66f5c3ac393fea244cb3a51463bc19f18f3e770e15c966fc351f63ab446fab868e88e703b47b29a59fc9ee832e7c54cd7bc184c9"}

func writeCacheModule(t *testing.T, root string, m CachedModule) {
	t.Helper()
	meta := "version: v1\nfiles_dir: files\n"
	if m == parent {
		meta += fmt.Sprintf("deps:\n  - name: %s\n    commit: %s\n    digest: %s\n", leaf.ModuleName, leaf.Commit, leaf.Digest)
	}
	writeFiles(t, m.dir(root), map[string]string{"module.yaml": meta, "files/example.proto": "syntax = \"proto3\";\n"})
}

func cacheFixture(t *testing.T, offline bool) (*MockBufCacheStore, *MockCommandRunner, GeneratorInput, CachedModuleRecord) {
	t.Helper()
	store := NewMockBufCacheStore(gomock.NewController(t))
	runner := NewMockCommandRunner()
	root := t.TempDir()
	t.Setenv("PATH", root)
	manifest := fmt.Sprintf(`{"protoc-gen-go":{"sha256":"%x"}}`, sha256.Sum256([]byte("plugin")))
	writeFiles(t, root, map[string]string{"checksums.json": manifest})
	require.NoError(t, os.WriteFile(filepath.Join(root, "protoc-gen-go"), []byte("plugin"), 0o700))
	cache := NewBufCache(store, runner, config.SdkGenerationConfig{CachePath: root, OfflineMode: offline,
		PluginChecksumsPath: filepath.Join(root, "checksums.json"), BufBinaryPath: "custom-buf", BufToken: t.Name()})
	input := GeneratorInput{RepoPath: t.TempDir(), OutputPath: t.TempDir(), ProtoFiles: []string{"user.proto"},
		Cache: cache, OrganizationId: "org", RepositoryId: "repo"}
	writeFiles(t, input.RepoPath, map[string]string{"buf.yaml": "# keep\nversion: v2\ndeps:\n  - buf.build/example/parent:main\n",
		"buf.gen.yaml": "# user template\n", "user.proto": "syntax = \"proto3\";\n"})
	writeCacheModule(t, filepath.Join(root, "org"), leaf)
	writeCacheModule(t, filepath.Join(root, "org"), parent)
	now := time.Now()
	row := CachedModuleRecord{Id: "id", RepositoryId: "repo", CachedModule: parent, Ref: "main", Status: "cached",
		Source: "manual", TransitiveDeps: []CachedModule{leaf}, LastSyncedAt: &now}
	return store, runner, input, row
}

func TestSplitModuleRef(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, module, ref string }{
		{"default label", "registry.example.org:443/org/api", ""},
		{"release branch", "buf.build/org/api", "release/v2"},
		{"private registry", "registry.example.org:443/org/api", "v1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := tc.module
			if tc.ref != "" {
				value += ":" + tc.ref
			}
			name, ref := splitModuleRef(value)
			assert.Equal(t, tc.module, name)
			assert.Equal(t, tc.ref, ref)
		})
	}
}

func TestOfflineCommittedLockPreflight(t *testing.T) {
	for _, tc := range []struct{ name, config string }{
		{"with declared dependency", "version: v2\ndeps:\n  - buf.build/example/parent\n"},
		{"lock only", "version: v2\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, runner, input, _ := cacheFixture(t, true)
			writeFiles(t, input.RepoPath, map[string]string{"buf.yaml": tc.config})
			pins := moduleSet{parent.ModuleName: parent, leaf.ModuleName: leaf}
			require.NoError(t, pins.writeLock(input.RepoPath, "v2"))
			root := filepath.Join(input.Cache.cfg.CachePath, "org")
			badFile := filepath.Join(leaf.dir(root), "files", "example.proto")
			require.NoError(t, os.WriteFile(badFile, []byte("changed"), 0o600))
			_, err := NewBufGoProtobufGenerator(runner).Generate(t.Context(), input)
			require.ErrorContains(t, err, leaf.ModuleName)
			assert.Empty(t, runner.Calls)
			assert.FileExists(t, badFile, "a committed lock must not evict shared cache entries")
			got, err := readLock(input.RepoPath)
			require.NoError(t, err)
			assert.Equal(t, pins, got)
		})
	}
}

func TestBufCacheSynthesis(t *testing.T) {
	for _, tc := range []string{"fresh", "seeded", "stale offline", "stale network", "stale denied", "missing", "missing leaf", "corrupt offline"} {
		t.Run(tc, func(t *testing.T) {
			offline := tc == "seeded" || strings.Contains(tc, "offline") || strings.HasPrefix(tc, "missing")
			store, runner, input, row := cacheFixture(t, offline)
			root := filepath.Join(input.Cache.cfg.CachePath, "org")
			if strings.HasPrefix(tc, "stale") {
				old := time.Now().Add(-72 * time.Hour)
				row.LastSyncedAt = &old
			}
			if tc == "seeded" || tc == "missing" {
				store.EXPECT().ListCachedPackages(gomock.Any(), "repo").Return(nil, nil)
				lookup := store.EXPECT().FindOrgSeedPackage(gomock.Any(), "org", "repo", parent.ModuleName, "main")
				if tc == "seeded" {
					row.RepositoryId = "sibling"
					lookup.Return(&row, nil)
					seed := row
					seed.Id, seed.RepositoryId, seed.Source = "", "repo", "seeded"
					store.EXPECT().UpsertCachedPackage(gomock.Any(), seed).Return(&seed, nil)
				} else {
					lookup.Return(nil, nil)
				}
			} else {
				store.EXPECT().ListCachedPackages(gomock.Any(), "repo").Return([]CachedModuleRecord{row}, nil)
			}
			if tc == "missing leaf" {
				require.NoError(t, os.RemoveAll(leaf.dir(root)))
			}
			if tc == "corrupt offline" {
				writeFiles(t, parent.dir(root), map[string]string{"files/example.proto": "changed"})
			}
			runner.RunFunc = func(ctx context.Context, name string, args []string, dir string) ([]byte, error) {
				assert.Equal(t, "custom-buf", name)
				env := command(ctx, name, args, dir).Environ()
				assert.Contains(t, env, "BUF_CACHE_DIR="+root)
				assert.Contains(t, env, "BUF_TOKEN="+t.Name())
				if args[0] == "dep" {
					if tc == "stale denied" {
						return nil, errors.New("permission denied")
					}
					return nil, errors.New("dial tcp: connection refused")
				}
				return nil, nil
			}
			_, err := NewBufGoProtobufGenerator(runner).Generate(t.Context(), input)
			switch tc {
			case "corrupt offline", "missing", "missing leaf":
				want := parent.ModuleName
				if tc == "missing leaf" {
					want = leaf.ModuleName
				}
				require.ErrorContains(t, err, want)
				assert.Empty(t, runner.Calls)
				return
			case "stale denied":
				require.ErrorContains(t, err, "permission denied")
				require.Len(t, runner.Calls, 1)
				return
			case "stale network":
				require.Len(t, runner.Calls, 2)
				assert.Equal(t, []string{"dep", "update"}, runner.Calls[0].Args)
			default:
				require.Len(t, runner.Calls, 1)
			}
			require.NoError(t, err)
			pins, err := readLock(input.RepoPath)
			require.NoError(t, err)
			assert.Equal(t, moduleSet{leaf.ModuleName: leaf, parent.ModuleName: parent}, pins)
			for name, want := range map[string]string{"buf.yaml": "# keep\nversion: v2\ndeps:\n  - buf.build/example/parent:main\n", "buf.gen.yaml": "# user template\n"} {
				got, err := os.ReadFile(filepath.Join(input.RepoPath, name))
				require.NoError(t, err)
				assert.Equal(t, want, string(got))
			}
		})
	}
}

func TestBufCacheRefreshAndCommittedLock(t *testing.T) {
	for _, tc := range []string{"corrupt", "multiple damaged pins", "missing", "committed", "manual"} {
		t.Run(tc, func(t *testing.T) {
			store, runner, input, row := cacheFixture(t, tc == "committed")
			root := filepath.Join(input.Cache.cfg.CachePath, "org")
			pins := moduleSet{leaf.ModuleName: leaf, parent.ModuleName: parent}
			if tc == "committed" || tc == "manual" {
				store.EXPECT().ListCachedPackages(gomock.Any(), "repo").Return(nil, nil)
			}
			if tc == "committed" {
				require.NoError(t, pins.writeLock(input.RepoPath, "v2"))
			} else if tc != "manual" {
				switch tc {
				case "multiple damaged pins":
					require.NoError(t, os.RemoveAll(filepath.Join(leaf.dir(root), "files")))
					writeFiles(t, parent.dir(root), map[string]string{"files/example.proto": "corrupted"})
				case "corrupt":
					writeFiles(t, leaf.dir(root), map[string]string{"files/example.proto": "corrupted"})
				default:
					require.NoError(t, os.RemoveAll(leaf.dir(root)))
				}
				store.EXPECT().ListCachedPackages(gomock.Any(), "repo").Return([]CachedModuleRecord{row}, nil)
			}
			runner.RunFunc = func(_ context.Context, _ string, args []string, dir string) ([]byte, error) {
				switch args[0] + " " + args[1] {
				case "dep update":
					assert.NotEqual(t, "committed", tc)
					if tc != "manual" {
						assert.NoDirExists(t, leaf.dir(root))
					}
					if tc == "multiple damaged pins" {
						assert.NoDirExists(t, parent.dir(root))
						writeCacheModule(t, root, parent)
					}
					writeCacheModule(t, root, leaf)
					return nil, pins.writeLock(dir, "v2")
				case "dep graph":
					return []byte(`[{"name":"buf.build/example/parent","deps":[{"name":"buf.build/example/leaf"}]}]`), nil
				}
				return nil, nil
			}
			store.EXPECT().UpsertCachedPackage(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, got CachedModuleRecord) (*CachedModuleRecord, error) {
				assert.Equal(t, parent, got.CachedModule)
				assert.Equal(t, []CachedModule{leaf}, got.TransitiveDeps)
				assert.Equal(t, "main", got.Ref)
				assert.Equal(t, "repo", got.RepositoryId)
				assert.Equal(t, "cached", got.Status)
				assert.NotNil(t, got.LastSyncedAt)
				if tc == "manual" {
					assert.Equal(t, "manual", got.Source)
				} else {
					assert.Equal(t, "auto", got.Source)
				}
				return &got, nil
			})
			if tc == "manual" {
				_, err := input.Cache.CachePackage(t.Context(), "org", "repo", parent.ModuleName, "main")
				require.NoError(t, err)
				assert.NoDirExists(t, runner.Calls[0].WorkDir)
			} else {
				_, err := NewBufGoProtobufGenerator(runner).Generate(t.Context(), input)
				require.NoError(t, err)
			}
		})
	}
}

func TestOfflineDocsFromInferredImports(t *testing.T) {
	store, runner, input, row := cacheFixture(t, true)
	input.ManagedByBuf = true
	require.NoError(t, os.Remove(filepath.Join(input.RepoPath, "buf.yaml")))
	writeFiles(t, input.RepoPath, map[string]string{
		"user.proto": "syntax = \"proto3\";\nimport \"acme/user.proto\";\n",
	})
	cfg := input.Cache.cfg
	cfg.CustomBsrModules = map[string]string{"acme/": parent.ModuleName + ":" + row.Ref}
	plugin := filepath.Join(cfg.CachePath, "protoc-gen-doc")
	require.NoError(t, os.WriteFile(plugin, []byte("docs"), 0o700))
	require.NoError(t, os.WriteFile(cfg.PluginChecksumsPath, fmt.Appendf(nil, `{"protoc-gen-doc":{"sha256":"%x"}}`, sha256.Sum256([]byte("docs"))), 0o600))
	input.Cache = NewBufCache(store, runner, cfg)
	store.EXPECT().ListCachedPackages(gomock.Any(), input.RepositoryId).Return([]CachedModuleRecord{row}, nil)
	_, err := NewDocumentationGenerator(runner).Generate(t.Context(), input)
	require.NoError(t, err)
	require.Len(t, runner.Calls, 1)
	assert.Equal(t, "generate", runner.Calls[0].Args[0])
	template, err := os.ReadFile(filepath.Join(input.RepoPath, BufGenTemplateName))
	require.NoError(t, err)
	assert.Contains(t, string(template), plugin)
	assert.NotContains(t, string(template), "remote:")
	pins, err := readLock(input.RepoPath)
	require.NoError(t, err)
	assert.Equal(t, moduleSet{parent.ModuleName: parent, leaf.ModuleName: leaf}, pins)
}

func TestBufCacheCoalescesAcrossCheckouts(t *testing.T) {
	_, runner, input, _ := cacheFixture(t, false)
	root := filepath.Join(input.Cache.cfg.CachePath, "org")
	dirs := []string{t.TempDir(), t.TempDir()}
	synctest.Test(t, func(t *testing.T) {
		ready := make(chan struct{})
		runner.RunFunc = func(_ context.Context, _ string, args []string, dir string) ([]byte, error) {
			if args[1] == "update" {
				<-ready
				return nil, moduleSet{leaf.ModuleName: leaf}.writeLock(dir, "v2")
			}
			return []byte(`[]`), nil
		}
		errs := make(chan error, 2)
		for _, dir := range dirs {
			go func() {
				_, err := input.Cache.refresh(t.Context(), root, bufWorkspaceDeps{dir, "v2", []string{leaf.ModuleName}})
				errs <- err
			}()
			synctest.Wait()
		}
		close(ready)
		for range dirs {
			require.NoError(t, <-errs)
		}
	})
	assert.Len(t, runner.Calls, 2)
	for _, dir := range dirs {
		pins, err := readLock(dir)
		require.NoError(t, err)
		assert.Equal(t, leaf, pins[leaf.ModuleName])
	}
}

func TestBufCacheLegacyAndIsolation(t *testing.T) {
	_, runner, input, _ := cacheFixture(t, true)
	_, a, err := input.Cache.environment(t.Context(), "one")
	require.NoError(t, err)
	_, b, err := input.Cache.environment(t.Context(), "two")
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
	_, _, err = input.Cache.environment(t.Context(), "../one")
	require.Error(t, err)
	legacy := leaf
	legacy.Digest = "shake256:ebe05ebc0252bd57d0c70f45ce43a7ad3bb904e22000277567a192aef9a3d91052b82019788550359e09728d432273b3c60bafe73ba9976abf3b13a09de50cf6"
	writeCacheModule(t, a, legacy)
	pins := moduleSet{}
	require.Error(t, pins.add(legacy, "v2"))
	require.NoError(t, pins.add(legacy, "v1"))
	require.NoError(t, pins.writeLock(input.RepoPath, "v1"))
	read, err := readLock(input.RepoPath)
	require.NoError(t, err)
	assert.Equal(t, pins, read)
	require.NoError(t, read.verify(a, []string{leaf.ModuleName}, false))
	require.ErrorContains(t, read.verify(b, []string{leaf.ModuleName}, false), leaf.ModuleName)
	_, err = input.Cache.CachePackage(t.Context(), "one", "repo", leaf.ModuleName, "")
	require.ErrorContains(t, err, "offline")
	assert.Empty(t, runner.Calls)
}

package sdkgenerator

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"hasir/api/pkg/config"
)

func TestPluginResolver(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	data := []byte("verified plugin")
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	manifest := make(map[string]map[string]string)
	for _, name := range []string{"protoc-gen-go", "protoc", "protoc-gen-doc"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), data, 0o700))
		manifest[name] = map[string]string{"sha256": digest, "version": "1"}
	}
	encoded, err := json.Marshal(manifest)
	require.NoError(t, err)
	cfg := config.SdkGenerationConfig{PluginChecksumsPath: filepath.Join(dir, "checksums.json")}
	require.NoError(t, os.WriteFile(cfg.PluginChecksumsPath, encoded, 0o600))
	input := GeneratorInput{RepoPath: t.TempDir(), OutputPath: t.TempDir(), ProtoFiles: []string{"example.proto"}, Plugins: NewPluginResolver(cfg)}
	writeFiles(t, input.RepoPath, map[string]string{"buf.yaml": "version: v2\n", "buf.lock": "version: v2\n"})
	runner := NewMockCommandRunner()
	template := func(g Generator) string {
		t.Helper()
		_, err := g.Generate(t.Context(), input)
		require.NoError(t, err)
		out, err := os.ReadFile(filepath.Join(input.RepoPath, BufGenTemplateName))
		require.NoError(t, err)
		return string(out)
	}
	goGen := NewBufGoProtobufGenerator(runner)
	for range 2 {
		got := template(goGen)
		assert.Contains(t, got, "local:")
		assert.Contains(t, got, filepath.Join(dir, "protoc-gen-go"))
		assert.Contains(t, got, "paths=source_relative")
		assert.NotContains(t, got, "remote:")
	}
	java := template(NewBufJavaProtobufGenerator(runner))
	assert.Contains(t, java, "protoc_builtin: java")
	assert.Contains(t, java, "protoc_path: "+filepath.Join(dir, "protoc"))
	assert.Contains(t, template(NewBufCsharpProtobufGenerator(runner)), "protoc_builtin: csharp")
	assert.Contains(t, template(NewDocumentationGenerator(runner)), filepath.Join(dir, "protoc-gen-doc"))

	core, logs := observer.New(zap.WarnLevel)
	t.Cleanup(zap.ReplaceGlobals(zap.New(core)))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "protoc-gen-go"), []byte("changed"), 0o700))
	assert.Contains(t, template(goGen), "remote: buf.build/protocolbuffers/go")
	require.Len(t, logs.All(), 1)
	assert.Equal(t, digest, logs.All()[0].ContextMap()["expected"])
	assert.Equal(t, fmt.Sprintf("%x", sha256.Sum256([]byte("changed"))), logs.All()[0].ContextMap()["actual"])
	cfg.PluginMode = "remote"
	input.Plugins = NewPluginResolver(cfg)
	assert.Contains(t, template(NewBufJavaProtobufGenerator(runner)), "remote: buf.build/protocolbuffers/java")

	runner.Reset()
	for _, tc := range []struct {
		mode    string
		offline bool
		want    string
	}{
		{"auto", true, "protoc-gen-go"}, {"local", false, "protoc-gen-go"},
		{"remote", true, "offline"}, {"unknown", false, "invalid plugin mode"},
	} {
		cfg.OfflineMode, cfg.PluginMode = tc.offline, tc.mode
		input.Plugins = NewPluginResolver(cfg)
		_, err := goGen.Generate(t.Context(), input)
		require.ErrorContains(t, err, tc.want)
	}
	cfg.PluginMode = "local"
	input.Plugins = NewPluginResolver(cfg)
	_, err = NewBufJsProtobufGenerator(runner).Generate(t.Context(), input)
	require.ErrorContains(t, err, "protoc-gen-js")
	require.NoError(t, os.WriteFile(cfg.PluginChecksumsPath, []byte("{}"), 0o600))
	input.Plugins = NewPluginResolver(cfg)
	_, err = goGen.Generate(t.Context(), input)
	require.ErrorContains(t, err, "missing checksum")
	require.NoError(t, os.Remove(cfg.PluginChecksumsPath))
	input.Plugins = NewPluginResolver(cfg)
	_, err = goGen.Generate(t.Context(), input)
	require.ErrorContains(t, err, "load checksum manifest")
	assert.Empty(t, runner.Calls)
}

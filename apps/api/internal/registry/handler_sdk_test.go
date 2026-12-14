package registry

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hasir/api/pkg/config"
	"hasir/api/pkg/sdkgenerator"
)

type sdkGitSession struct {
	fakeSshSession
	input  io.Reader
	output bytes.Buffer
}

func (s *sdkGitSession) Read(p []byte) (int, error) {
	if s.input == nil {
		return 0, io.EOF
	}
	return s.input.Read(p)
}
func (s *sdkGitSession) Write(p []byte) (int, error) { return s.output.Write(p) }

func TestPublishedSdkGitReads(t *testing.T) {
	const (
		alias  = "acme/orders/go-protobuf"
		commit = "0123456789abcdef0123456789abcdef01234567"
		pinned = "acme/orders/" + commit + "/go-protobuf"
	)
	root := t.TempDir()
	svc := NewService(nil, nil, nil, &config.Config{SdkGeneration: config.SdkGenerationConfig{
		OfflineMode: true, OutputPath: root,
	}}).(*service)
	ctx := sdkgenerator.WithEnv(t.Context(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := sdkgenerator.NewDefaultCommandRunner().Run(ctx, "git", args, dir)
		require.NoError(t, err)
		return strings.TrimSpace(string(out))
	}

	// Use the same publishing step that commits and tags the offline generator's output.
	pinnedDir := filepath.Join(root, pinned)
	require.NoError(t, os.MkdirAll(pinnedDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(pinnedDir, "order.pb.go"), []byte("package orders\n\ntype Order struct{}\n"), 0o600))
	require.NoError(t, svc.commitSdkToRepo(ctx, "acme", "orders", commit, SdkGoProtobuf))
	pinnedHead := git(pinnedDir, "rev-parse", "HEAD")

	aliasDir := filepath.Join(root, alias)
	git(root, "clone", pinnedDir, aliasDir)
	git(aliasDir, "-c", "user.name=SDK Test", "-c", "user.email=sdk@example.test", "commit", "--allow-empty", "-m", "Advance alias")
	aliasHead := git(aliasDir, "rev-parse", "HEAD")
	require.NotEqual(t, pinnedHead, aliasHead)

	httpHandler := NewSdkHttpHandler(root)
	sshHandler := NewSdkSshHandler(root)
	for _, tc := range []struct{ name, path, head, tag string }{
		{"commit", pinned, pinnedHead, commit},
		{"alias", alias, aliasHead, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			urlPath := "/sdk/" + tc.path
			request := func(method, path string, body io.Reader) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, "https://registry.example.test:8443"+path, body)
				w := httptest.NewRecorder()
				httpHandler.ServeHTTP(w, req)
				return w
			}
			discovery := request(http.MethodGet, urlPath+".git/orders/v1?go-get=1", nil)
			require.Equal(t, http.StatusOK, discovery.Code)
			assert.Contains(t, discovery.Body.String(), `content="registry.example.test`+urlPath+` git https://registry.example.test:8443`+urlPath+`"`)

			refs := request(http.MethodGet, urlPath+".git/info/refs?service=git-upload-pack", nil)
			require.Equal(t, http.StatusOK, refs.Code)
			assert.Equal(t, "application/x-git-upload-pack-advertisement", refs.Header().Get("Content-Type"))
			assert.Equal(t, "no-cache", refs.Header().Get("Cache-Control"))
			assert.True(t, strings.HasPrefix(refs.Body.String(), "001e# service=git-upload-pack\n0000"))
			assert.Contains(t, refs.Body.String(), tc.head+" HEAD\x00")
			if tc.tag != "" {
				assert.Contains(t, refs.Body.String(), tc.head+" refs/tags/"+tc.tag+"\n")
			}
			// Request no-progress because the HTTP handler combines Git stderr and stdout.
			want := "want " + tc.head + " no-progress\n"
			payload := fmt.Sprintf("%04x%s00000009done\n", len(want)+4, want)
			pack := request(http.MethodPost, urlPath+".git/git-upload-pack", strings.NewReader(payload))
			require.Equal(t, http.StatusOK, pack.Code)
			assert.Equal(t, "application/x-git-upload-pack-result", pack.Header().Get("Content-Type"))
			assert.Equal(t, "no-cache", pack.Header().Get("Cache-Control"))
			assert.True(t, bytes.HasPrefix(pack.Body.Bytes(), []byte("0008NAK\nPACK")))

			session := &sdkGitSession{
				fakeSshSession: fakeSshSession{rawCmd: "git-upload-pack '" + urlPath + ".git'"},
				input:          strings.NewReader(payload),
			}
			require.NoError(t, sshHandler.HandleSession(session, "member"), "%s", &session.stderr)
			assert.Contains(t, session.output.String(), tc.head+" HEAD\x00")
			assert.Contains(t, session.output.String(), "0008NAK\nPACK")
		})
	}
}

func TestSdkGitHTTPRejectsUnavailableRequests(t *testing.T) {
	root := t.TempDir()
	const alias = "/sdk/acme/orders/go-protobuf"
	// These requests must be rejected before Git runs.
	require.NoError(t, os.MkdirAll(filepath.Join(root, "acme/orders/go-protobuf/.git"), 0o700))
	h := NewSdkHttpHandler(root)
	for _, tc := range []struct {
		name, method, path string
		status             int
		message            string
	}{
		{"receive-pack discovery", http.MethodGet, alias + "/info/refs?service=git-receive-pack", http.StatusForbidden, "read-only"},
		{"receive-pack post", http.MethodPost, alias + "/git-receive-pack", http.StatusForbidden, "read-only"},
		{"missing service", http.MethodGet, alias + "/info/refs", http.StatusBadRequest, "Only git-upload-pack"},
		{"upload-pack isn't GET", http.MethodGet, alias + "/git-upload-pack", http.StatusNotFound, "Not found"},
		{"short SDK path", http.MethodGet, "/sdk/acme/orders", http.StatusNotFound, "Invalid SDK path"},
		{"misplaced SDK type", http.MethodGet, "/sdk/acme/go-protobuf/orders/info/refs", http.StatusNotFound, "Invalid SDK path"},
		{"invalid commit", http.MethodGet, "/sdk/acme/orders/%2e%2e/go-protobuf/info/refs", http.StatusBadRequest, "invalid path component"},
		{"unknown commit despite existing alias", http.MethodGet, "/sdk/acme/orders/unknown/go-protobuf/info/refs", http.StatusNotFound, "SDK repository not found"},
		{"missing legacy SDK", http.MethodGet, "/sdk/acme/orders/legacy-sdk.git/info/refs", http.StatusNotFound, "SDK repository not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			assert.Equal(t, tc.status, w.Code)
			assert.Contains(t, w.Body.String(), tc.message)
		})
	}
}

func TestSdkGitSSHSessionCommands(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "acme/orders/go-protobuf"), 0o700))
	h := NewSdkSshHandler(root)
	t.Run("authentication banner", func(t *testing.T) {
		session := &sdkGitSession{}
		require.NoError(t, h.HandleSession(session, "member"))
		assert.Contains(t, session.output.String(), "SSH connection successful!")
	})
	for _, tc := range []struct{ name, command, message string }{
		{"no argument", "git-upload-pack", "invalid command format"},
		{"push denied", "git-receive-pack '/sdk/acme/orders/go-protobuf.git'", "read-only"},
		{"unknown command", "git-upload-archive '/sdk/acme/orders/go-protobuf.git'", "unsupported git command"},
		{"non-SDK path", "git-upload-pack '/acme/orders/go-protobuf.git'", "must start with 'sdk/'"},
		{"short SDK path", "git-upload-pack '/sdk/acme/orders'", "invalid SDK path format:"},
		{"invalid commit", "git-upload-pack '/sdk/acme/orders/../go-protobuf.git'", "invalid path component"},
		{"missing commit repository", "git-upload-pack '/sdk/acme/orders/unknown/go-protobuf.git'", "SDK repository not found"},
		{"not a Git repository", "git-upload-pack '/sdk/acme/orders/go-protobuf.git'", "not a git repository"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := &sdkGitSession{fakeSshSession: fakeSshSession{rawCmd: tc.command}}
			require.ErrorContains(t, h.HandleSession(session, "member"), tc.message)
			assert.Empty(t, session.output.String())
		})
	}
}

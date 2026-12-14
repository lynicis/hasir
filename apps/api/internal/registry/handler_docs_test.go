package registry

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestDocumentationStorageFailures(t *testing.T) {
	const outsideContent = "outside SDK root"
	for _, tc := range []struct {
		name, shape, message string
		status               int
	}{
		{"missing SDK root", "missing", "Documentation not found", http.StatusNotFound},
		{"SDK root is a file", "file", "Internal server error", http.StatusInternalServerError},
		{"documentation is a directory", "directory", "Internal server error", http.StatusInternalServerError},
		{"documentation symlink escapes root", "symlink", "Internal server error", http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			root := filepath.Join(base, "sdk")
			index := filepath.Join(root, "acme/orders/commit/docs/index.md")
			switch tc.shape {
			case "file":
				require.NoError(t, os.WriteFile(root, nil, 0o600))
			case "directory":
				require.NoError(t, os.MkdirAll(index, 0o700))
			case "symlink":
				require.NoError(t, os.MkdirAll(filepath.Dir(index), 0o700))
				outside := filepath.Join(base, "outside.md")
				require.NoError(t, os.WriteFile(outside, []byte(outsideContent), 0o600))
				require.NoError(t, os.Symlink(outside, index))
			}

			ctrl := gomock.NewController(t)
			svc, repo := NewMockService(ctrl), NewMockRepository(ctrl)
			repo.EXPECT().GetRepositoryById(gomock.Any(), "orders").Return(&RepositoryDTO{Id: "orders", OrganizationId: "acme"}, nil)
			svc.EXPECT().ValidateSshAccess(gomock.Any(), "member", filepath.Join(DefaultReposPath, "orders"), SshOperationRead).Return(true, nil)
			h := NewDocumentationHttpHandler(svc, repo, []byte(t.Name()), root)
			req := httptest.NewRequest(http.MethodGet, "/docs/acme/orders/commit", nil)
			req.Header.Set("Authorization", bearerToken(t, t.Name(), "member"))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			assert.Equal(t, tc.status, w.Code)
			assert.Contains(t, w.Body.String(), tc.message)
			assert.NotContains(t, w.Body.String(), outsideContent)
		})
	}
}

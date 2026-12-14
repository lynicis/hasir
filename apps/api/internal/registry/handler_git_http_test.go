package registry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"hasir/api/internal/user"
)

type gitStreamFunc func(context.Context, string, []string, string, io.Reader, io.Writer, io.Writer) error

func (stream gitStreamFunc) Stream(ctx context.Context, name string, args []string, dir string, stdin io.Reader, stdout, stderr io.Writer) error {
	return stream(ctx, name, args, dir, stdin, stdout, stderr)
}

func TestGitHTTPAliases(t *testing.T) {
	for _, alias := range []string{gitAddressTestID, "acme/payments.git"} {
		for _, tc := range []struct {
			method, endpoint, command string
			operation                 SshOperation
		}{
			{http.MethodGet, "info/refs?service=git-upload-pack", "git-upload-pack", SshOperationRead},
			{http.MethodGet, "info/refs?service=git-receive-pack", "git-receive-pack", SshOperationWrite},
			{http.MethodPost, "git-upload-pack", "git-upload-pack", SshOperationRead},
			{http.MethodPost, "git-receive-pack", "git-receive-pack", SshOperationWrite},
		} {
			t.Run(alias+"/"+tc.endpoint, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				users, repos, svc := user.NewMockRepository(ctrl), NewMockRepository(ctrl), NewMockService(ctrl)
				root := t.TempDir()
				path := filepath.Join(root, gitAddressTestID)
				users.EXPECT().GetUserByApiKey(gomock.Any(), "valid-key").Return(&user.UserDTO{Id: "member"}, nil)
				if alias == "acme/payments.git" {
					repos.EXPECT().GetRepositoryBySlug(gomock.Any(), "acme", "payments").Return(&RepositoryDTO{Id: gitAddressTestID, Path: path}, nil)
				}
				svc.EXPECT().ValidateSshAccess(gomock.Any(), "member", path, tc.operation).Return(true, nil)
				h := NewGitHttpHandler(svc, users, repos, root)
				called := false
				h.runner = gitStreamFunc(func(_ context.Context, name string, args []string, dir string, stdin io.Reader, stdout, stderr io.Writer) error {
					called = true
					assert.Equal(t, tc.command, name)
					assert.Empty(t, dir)
					assert.Equal(t, stdout, stderr)
					if tc.method == http.MethodGet {
						assert.Equal(t, []string{"--stateless-rpc", "--advertise-refs", path}, args)
						assert.Nil(t, stdin)
					} else {
						assert.Equal(t, []string{"--stateless-rpc", path}, args)
						body, err := io.ReadAll(stdin)
						require.NoError(t, err)
						assert.Equal(t, "packet", string(body))
					}
					_, err := io.WriteString(stdout, "streamed")
					require.NoError(t, err)
					// With no bare repository in this dispatch test, stop before the SDK hook.
					return errors.New("no Git child process in dispatch test")
				})
				req := httptest.NewRequest(tc.method, "/git/"+alias+"/"+tc.endpoint, strings.NewReader("packet"))
				req.SetBasicAuth("user", "valid-key")
				response := httptest.NewRecorder()
				h.ServeHTTP(response, req)
				require.True(t, called)
				assert.Equal(t, http.StatusOK, response.Code)
				assert.Contains(t, response.Body.String(), "streamed")
			})
		}
	}
}

func TestGitHTTPPushLookupFailure(t *testing.T) {
	ctrl := gomock.NewController(t)
	users, repos, svc := user.NewMockRepository(ctrl), NewMockRepository(ctrl), NewMockService(ctrl)
	h := NewGitHttpHandler(svc, users, repos, t.TempDir())
	users.EXPECT().GetUserByApiKey(gomock.Any(), t.Name()).Return(&user.UserDTO{Id: "member"}, nil).Times(3)
	request := func(service string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/git/acme/payments.git/info/refs?service="+service, nil)
		req.SetBasicAuth("member", t.Name())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		assert.Equal(t, status, w.Code)
		assert.NotContains(t, w.Body.String(), "internal failure")
	}

	request("unknown", http.StatusBadRequest)
	lookupErr := errors.New("internal failure")
	repos.EXPECT().GetRepositoryBySlug(gomock.Any(), "acme", "payments").Return(nil, lookupErr)
	request(gitReceivePack, http.StatusInternalServerError)
	repos.EXPECT().GetRepositoryBySlug(gomock.Any(), "acme", "payments").Return(&RepositoryDTO{Id: gitAddressTestID}, nil)
	svc.EXPECT().ValidateSshAccess(gomock.Any(), "member", filepath.Join(h.reposPath, gitAddressTestID), SshOperationWrite).Return(false, lookupErr)
	request(gitReceivePack, http.StatusInternalServerError)
}

func TestGitHTTPUnavailableReadableAddress(t *testing.T) {
	ctrl := gomock.NewController(t)
	users, repos, svc := user.NewMockRepository(ctrl), NewMockRepository(ctrl), NewMockService(ctrl)
	root := t.TempDir()
	users.EXPECT().GetUserByApiKey(gomock.Any(), "valid-key").Return(&user.UserDTO{Id: "outsider"}, nil).Times(3)
	repos.EXPECT().GetRepositoryBySlug(gomock.Any(), "other", "payments").Return(nil, ErrRepositoryNotFound)
	repos.EXPECT().GetRepositoryBySlug(gomock.Any(), "acme", "payments").Return(&RepositoryDTO{Id: gitAddressTestID}, nil)
	svc.EXPECT().ValidateSshAccess(gomock.Any(), "outsider", filepath.Join(root, gitAddressTestID), SshOperationRead).Return(false, nil)
	h := NewGitHttpHandler(svc, users, repos, root)
	h.runner = gitStreamFunc(func(context.Context, string, []string, string, io.Reader, io.Writer, io.Writer) error {
		t.Fatal("rejected address invoked Git")
		return nil
	})
	request := func(address string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/git/"+address+"/info/refs?service=git-upload-pack", nil)
		req.SetBasicAuth("user", "valid-key")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	missing := request("other/payments.git")
	denied := request("acme/payments.git")
	assert.Equal(t, http.StatusForbidden, missing.Code)
	assert.Equal(t, missing.Code, denied.Code)
	assert.Equal(t, missing.Body.String(), denied.Body.String())
	assert.Equal(t, http.StatusBadRequest, request("acme%2Fpayments.git").Code)
}

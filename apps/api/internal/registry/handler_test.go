package registry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"connectrpc.com/validate"
	"github.com/go-git/go-git/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"hasir/api/internal/user"
	"hasir/api/pkg/authentication"
	registryv1 "hasir/proto/gen/go/registry/v1"
	"hasir/proto/gen/go/registry/v1/registryv1connect"
	"hasir/proto/gen/go/shared"
)

var ErrRepositoryNotFound = connect.NewError(connect.CodeNotFound, errors.New("repository not found"))

func TestNewHandler(t *testing.T) {
	t.Run("creates handler with service and repository", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		h := NewHandler(mockService, mockRepository)

		require.NotNil(t, h)
		assert.Equal(t, mockService, h.service)
		assert.Equal(t, mockRepository, h.repository)
		assert.Empty(t, h.interceptors)
	})

	t.Run("creates handler with interceptors", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		interceptor1 := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
			return next
		})
		interceptor2 := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
			return next
		})

		h := NewHandler(mockService, mockRepository, interceptor1, interceptor2)

		require.NotNil(t, h)
		assert.Len(t, h.interceptors, 2)
	})
}

func TestHandler_RegisterRoutes(t *testing.T) {
	t.Run("returns path and handler", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		h := NewHandler(mockService, mockRepository)
		path, httpHandler := h.RegisterRoutes()

		assert.Equal(t, "/"+registryv1connect.RegistryServiceName+"/", path)
		require.NotNil(t, httpHandler)
	})
}

func TestHandler_CachedPackages(t *testing.T) {
	ctx := t.Context()
	svc := NewMockService(gomock.NewController(t))
	_, handler := NewHandler(svc, nil, validate.NewInterceptor()).RegisterRoutes()
	server := httptest.NewServer(handler)
	defer server.Close()
	client := registryv1connect.NewRegistryServiceClient(server.Client(), server.URL)
	const repoID = "5234c3a9-4716-4cc1-86ac-399b678dc896"
	const packageID = "362b7ef7-9efe-44c6-a3fb-b9c9a087b093"
	pkg := &registryv1.CachedPackage{Id: packageID, RepositoryId: repoID, ModuleName: "buf.build/example/test", Ref: "main",
		Source: registryv1.CachedPackageSource_CACHED_PACKAGE_SOURCE_MANUAL, Status: registryv1.CachedPackageStatus_CACHED_PACKAGE_STATUS_CACHED}
	list := connect.NewRequest(&registryv1.GetRepositoryCachedPackagesRequest{RepositoryId: repoID})
	add := connect.NewRequest(&registryv1.CacheRepositoryPackageRequest{RepositoryId: repoID, ModuleName: pkg.ModuleName, Ref: pkg.Ref})
	refresh := connect.NewRequest(&registryv1.RefreshRepositoryCachedPackageRequest{RepositoryId: repoID, PackageId: packageID})
	remove := connect.NewRequest(&registryv1.DeleteRepositoryCachedPackageRequest{RepositoryId: repoID, PackageId: packageID})

	svc.EXPECT().GetRepositoryCachedPackages(gomock.Any(), gomock.Any()).Return(
		&registryv1.GetRepositoryCachedPackagesResponse{Packages: []*registryv1.CachedPackage{pkg}}, nil)
	svc.EXPECT().CacheRepositoryPackage(gomock.Any(), gomock.Any()).Return(pkg, nil)
	svc.EXPECT().RefreshRepositoryCachedPackage(gomock.Any(), gomock.Any()).Return(pkg, nil)
	svc.EXPECT().DeleteRepositoryCachedPackage(gomock.Any(), gomock.Any()).Return(nil)
	listed, err := client.GetRepositoryCachedPackages(ctx, list)
	require.NoError(t, err)
	require.Len(t, listed.Msg.Packages, 1)
	assert.Equal(t, packageID, listed.Msg.Packages[0].Id)
	added, err := client.CacheRepositoryPackage(ctx, add)
	require.NoError(t, err)
	assert.Equal(t, pkg.ModuleName, added.Msg.ModuleName)
	refreshed, err := client.RefreshRepositoryCachedPackage(ctx, refresh)
	require.NoError(t, err)
	assert.Equal(t, packageID, refreshed.Msg.Id)
	_, err = client.DeleteRepositoryCachedPackage(ctx, remove)
	require.NoError(t, err)

	denied := connect.NewError(connect.CodePermissionDenied, errors.New("denied"))
	svc.EXPECT().GetRepositoryCachedPackages(gomock.Any(), gomock.Any()).Return(nil, denied)
	svc.EXPECT().CacheRepositoryPackage(gomock.Any(), gomock.Any()).Return(nil, denied)
	svc.EXPECT().RefreshRepositoryCachedPackage(gomock.Any(), gomock.Any()).Return(nil, denied)
	svc.EXPECT().DeleteRepositoryCachedPackage(gomock.Any(), gomock.Any()).Return(denied)
	_, err = client.GetRepositoryCachedPackages(ctx, list)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = client.CacheRepositoryPackage(ctx, add)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = client.RefreshRepositoryCachedPackage(ctx, refresh)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = client.DeleteRepositoryCachedPackage(ctx, remove)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))

	for _, bad := range []*registryv1.CacheRepositoryPackageRequest{
		{RepositoryId: repoID, ModuleName: "buf.build/../test"},
		{RepositoryId: repoID, ModuleName: "other.example/org/test"},
		{RepositoryId: repoID, ModuleName: pkg.ModuleName, Ref: "bad\nref"},
		{ModuleName: pkg.ModuleName},
	} {
		_, err = client.CacheRepositoryPackage(ctx, connect.NewRequest(bad))
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	}
}

func TestHandler_CreateRepository(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			CreateRepository(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.CreateRepositoryRequest) error {
				assert.Equal(t, "test-repo", req.GetName())
				return nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.CreateRepository(context.Background(), connect.NewRequest(&registryv1.CreateRepositoryRequest{
			Name: "test-repo",
		}))
		require.NoError(t, err)
	})

	t.Run("service error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			CreateRepository(gomock.Any(), gomock.Any()).
			Return(connect.NewError(connect.CodeAlreadyExists, errors.New("repository already exists")))

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.CreateRepository(context.Background(), connect.NewRequest(&registryv1.CreateRepositoryRequest{
			Name: "existing-repo",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeAlreadyExists, connectErr.Code())
	})
}

func TestHandler_GetRepository(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetRepository(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.GetRepositoryRequest) (*registryv1.Repository, error) {
				assert.Equal(t, "test-repo-id", req.GetId())
				return &registryv1.Repository{
					Id:   "test-repo-id",
					Name: "test-repo",
				}, nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetRepository(context.Background(), connect.NewRequest(&registryv1.GetRepositoryRequest{
			Id: "test-repo-id",
		}))
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "test-repo-id", resp.Msg.GetId())
		assert.Equal(t, "test-repo", resp.Msg.GetName())
	})

	t.Run("service error - repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetRepository(gomock.Any(), gomock.Any()).
			Return(nil, ErrRepositoryNotFound)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetRepository(context.Background(), connect.NewRequest(&registryv1.GetRepositoryRequest{
			Id: "nonexistent-repo-id",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeNotFound, connectErr.Code())
	})

	t.Run("service error - permission denied", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetRepository(gomock.Any(), gomock.Any()).
			Return(nil, connect.NewError(connect.CodePermissionDenied, errors.New("you are not a member of this organization")))

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetRepository(context.Background(), connect.NewRequest(&registryv1.GetRepositoryRequest{
			Id: "test-repo-id",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodePermissionDenied, connectErr.Code())
	})
}

func TestHandler_GetRepositories(t *testing.T) {
	t.Run("success with repositories", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetRepositories(gomock.Any(), (*string)(nil), 1, 10).
			Return(&registryv1.GetRepositoriesResponse{
				Repositories: []*registryv1.Repository{
					{Id: "repo-1", Name: "first-repo"},
					{Id: "repo-2", Name: "second-repo"},
				},
				NextPage:  0,
				TotalPage: 1,
			}, nil)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetRepositories(context.Background(), connect.NewRequest(&registryv1.GetRepositoriesRequest{}))
		require.NoError(t, err)
		assert.Len(t, resp.Msg.GetRepositories(), 2)
		assert.Equal(t, "repo-1", resp.Msg.GetRepositories()[0].GetId())
		assert.Equal(t, "first-repo", resp.Msg.GetRepositories()[0].GetName())
		assert.Equal(t, "repo-2", resp.Msg.GetRepositories()[1].GetId())
		assert.Equal(t, "second-repo", resp.Msg.GetRepositories()[1].GetName())
	})

	t.Run("success with empty repositories", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetRepositories(gomock.Any(), (*string)(nil), 1, 10).
			Return(&registryv1.GetRepositoriesResponse{
				Repositories: []*registryv1.Repository{},
				NextPage:     0,
				TotalPage:    1,
			}, nil)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetRepositories(context.Background(), connect.NewRequest(&registryv1.GetRepositoriesRequest{}))
		require.NoError(t, err)
		assert.Empty(t, resp.Msg.GetRepositories())
	})

	t.Run("repository error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetRepositories(gomock.Any(), (*string)(nil), 1, 10).
			Return(nil, connect.NewError(connect.CodeInternal, errors.New("database error")))

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetRepositories(context.Background(), connect.NewRequest(&registryv1.GetRepositoriesRequest{}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeInternal, connectErr.Code())
	})
}

func TestHandler_UpdateRepository(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			UpdateRepository(gomock.Any(), gomock.Any()).
			Return(nil).
			Times(1)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.UpdateRepository(context.Background(), connect.NewRequest(&registryv1.UpdateRepositoryRequest{
			Id:         "test-repo-id",
			Name:       "test-repo",
			Visibility: shared.Visibility_VISIBILITY_PRIVATE,
		}))

		assert.NoError(t, err)
		assert.NotNil(t, resp)
	})

	t.Run("service error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			UpdateRepository(gomock.Any(), gomock.Any()).
			Return(connect.NewError(connect.CodeInternal, errors.New("database error"))).
			Times(1)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.UpdateRepository(context.Background(), connect.NewRequest(&registryv1.UpdateRepositoryRequest{
			Id:         "test-repo-id",
			Name:       "test-repo",
			Visibility: shared.Visibility_VISIBILITY_PRIVATE,
		}))

		assert.Error(t, err)
		assert.Nil(t, resp)
	})
}

func TestHandler_DeleteRepository(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			DeleteRepository(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.DeleteRepositoryRequest) error {
				assert.Equal(t, "test-repo-id", req.GetRepositoryId())
				return nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.DeleteRepository(context.Background(), connect.NewRequest(&registryv1.DeleteRepositoryRequest{
			RepositoryId: "test-repo-id",
		}))
		require.NoError(t, err)
	})

	t.Run("service error - repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			DeleteRepository(gomock.Any(), gomock.Any()).
			Return(ErrRepositoryNotFound)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.DeleteRepository(context.Background(), connect.NewRequest(&registryv1.DeleteRepositoryRequest{
			RepositoryId: "nonexistent-repo-id",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeNotFound, connectErr.Code())
	})

	t.Run("service error - internal error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			DeleteRepository(gomock.Any(), gomock.Any()).
			Return(connect.NewError(connect.CodeInternal, errors.New("database error")))

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.DeleteRepository(context.Background(), connect.NewRequest(&registryv1.DeleteRepositoryRequest{
			RepositoryId: "test-repo-id",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeInternal, connectErr.Code())
	})
}

func TestNewGitSshHandler(t *testing.T) {
	t.Run("creates handler with service and repos path", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)

		h := NewGitSshHandler(mockService, nil, DefaultReposPath)

		require.NotNil(t, h)
		assert.Equal(t, mockService, h.service)
		assert.Equal(t, DefaultReposPath, h.reposPath)
	})
}

func TestNewGitHttpHandler(t *testing.T) {
	t.Run("creates handler with service user repo and repos path", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)

		h := NewGitHttpHandler(mockService, nil, nil, DefaultReposPath)

		require.NotNil(t, h)
		assert.Equal(t, mockService, h.service)
		assert.Equal(t, DefaultReposPath, h.reposPath)
	})
}

func TestGitHttpHandler_ServeHTTP(t *testing.T) {
	t.Run("returns 404 for empty repo path", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockUserRepo := user.NewMockRepository(ctrl)

		mockUserRepo.EXPECT().
			GetUserByApiKey(gomock.Any(), "valid-key").
			Return(&user.UserDTO{Id: "user-123"}, nil)

		h := NewGitHttpHandler(mockService, mockUserRepo, nil, DefaultReposPath)

		req := httptest.NewRequest(http.MethodGet, "/git/", nil)
		req.SetBasicAuth("user", "valid-key")
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("returns 401 when no auth provided", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)

		h := NewGitHttpHandler(mockService, nil, nil, DefaultReposPath)

		req := httptest.NewRequest(http.MethodGet, "/git/repo-uuid/info/refs?service=git-upload-pack", nil)
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Contains(t, w.Header().Get("WWW-Authenticate"), "Basic")
	})

	t.Run("returns 401 for invalid API key", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockUserRepo := user.NewMockRepository(ctrl)

		mockUserRepo.EXPECT().
			GetUserByApiKey(gomock.Any(), "invalid-key").
			Return(nil, connect.NewError(connect.CodeNotFound, errors.New("api key not found")))

		h := NewGitHttpHandler(mockService, mockUserRepo, nil, DefaultReposPath)

		req := httptest.NewRequest(http.MethodGet, "/git/repo-uuid/info/refs?service=git-upload-pack", nil)
		req.SetBasicAuth("user", "invalid-key")
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("returns 403 when access denied", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockUserRepo := user.NewMockRepository(ctrl)

		mockUserRepo.EXPECT().
			GetUserByApiKey(gomock.Any(), "valid-key").
			Return(&user.UserDTO{Id: "user-123"}, nil)

		mockService.EXPECT().
			ValidateSshAccess(gomock.Any(), "user-123", filepath.Join(DefaultReposPath, gitAddressTestID), SshOperationRead).
			Return(false, nil)

		h := NewGitHttpHandler(mockService, mockUserRepo, nil, DefaultReposPath)

		req := httptest.NewRequest(http.MethodGet, "/git/"+gitAddressTestID+"/info/refs?service=git-upload-pack", nil)
		req.SetBasicAuth("user", "valid-key")
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("returns 404 for unknown subpath after auth", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockUserRepo := user.NewMockRepository(ctrl)

		mockUserRepo.EXPECT().
			GetUserByApiKey(gomock.Any(), "valid-key").
			Return(&user.UserDTO{Id: "user-123"}, nil)

		h := NewGitHttpHandler(mockService, mockUserRepo, nil, DefaultReposPath)

		req := httptest.NewRequest(http.MethodGet, "/git/"+gitAddressTestID+"/unknown", nil)
		req.SetBasicAuth("user", "valid-key")
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("successfully handles info/refs", func(t *testing.T) {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not installed")
		}

		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockUserRepo := user.NewMockRepository(ctrl)

		tempDir, err := os.MkdirTemp("", "git-test")
		require.NoError(t, err)
		defer func() {
			_ = os.RemoveAll(tempDir)
		}()

		repoName := gitAddressTestID
		repoPath := filepath.Join(tempDir, repoName)
		err = os.MkdirAll(repoPath, 0755)
		require.NoError(t, err)

		cmd := exec.Command("git", "init", "--bare", repoPath)
		err = cmd.Run()
		require.NoError(t, err)

		mockUserRepo.EXPECT().
			GetUserByApiKey(gomock.Any(), "valid-key").
			Return(&user.UserDTO{Id: "user-123"}, nil)

		mockService.EXPECT().
			ValidateSshAccess(gomock.Any(), "user-123", repoPath, SshOperationRead).
			Return(true, nil)

		h := NewGitHttpHandler(mockService, mockUserRepo, nil, tempDir)

		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/git/%s/info/refs?service=git-upload-pack", repoName), nil)
		req.SetBasicAuth("user", "valid-key")
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, w.Header().Get("Content-Type"), "application/x-git-upload-pack-advertisement")
		require.Contains(t, w.Body.String(), "# service=git-upload-pack")
	})

	t.Run("successfully handles info/refs with .git suffix", func(t *testing.T) {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not installed")
		}

		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockUserRepo := user.NewMockRepository(ctrl)

		tempDir, err := os.MkdirTemp("", "git-test")
		require.NoError(t, err)
		defer func() {
			_ = os.RemoveAll(tempDir)
		}()

		repoName := gitAddressTestID
		repoPath := filepath.Join(tempDir, repoName)
		err = os.MkdirAll(repoPath, 0755)
		require.NoError(t, err)

		cmd := exec.Command("git", "init", "--bare", repoPath)
		err = cmd.Run()
		require.NoError(t, err)

		mockUserRepo.EXPECT().
			GetUserByApiKey(gomock.Any(), "valid-key").
			Return(&user.UserDTO{Id: "user-123"}, nil)

		mockService.EXPECT().
			ValidateSshAccess(gomock.Any(), "user-123", repoPath, SshOperationRead).
			Return(true, nil)

		h := NewGitHttpHandler(mockService, mockUserRepo, nil, tempDir)

		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/git/%s.git/info/refs?service=git-upload-pack", repoName), nil)
		req.SetBasicAuth("user", "valid-key")
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, w.Header().Get("Content-Type"), "application/x-git-upload-pack-advertisement")
	})
}

func TestHandler_GetCommits(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		expectedCommits := &registryv1.GetCommitsResponse{
			Commits: []*registryv1.Commit{
				{
					Id:      "abc123",
					Message: "Initial commit",
					User: &registryv1.Commit_User{
						Id:       "user@example.com",
						Username: "Test User",
					},
				},
			},
			NextPage:  int32(0),
			TotalPage: int32(1),
		}

		mockService.EXPECT().
			GetCommits(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.GetCommitsRequest) (*registryv1.GetCommitsResponse, error) {
				require.Equal(t, "test-repo-id", req.GetId())
				return expectedCommits, nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetCommits(context.Background(), connect.NewRequest(&registryv1.GetCommitsRequest{
			Id: "test-repo-id",
		}))
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Msg.GetCommits(), 1)
		assert.Equal(t, "abc123", resp.Msg.GetCommits()[0].GetId())
		assert.Equal(t, "Initial commit", resp.Msg.GetCommits()[0].GetMessage())
		assert.Equal(t, "user@example.com", resp.Msg.GetCommits()[0].GetUser().GetId())
		assert.Equal(t, "Test User", resp.Msg.GetCommits()[0].GetUser().GetUsername())
	})

	t.Run("service error - repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetCommits(gomock.Any(), gomock.Any()).
			Return(nil, ErrRepositoryNotFound)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetCommits(context.Background(), connect.NewRequest(&registryv1.GetCommitsRequest{
			Id: "non-existent-repo",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeNotFound, connectErr.Code())
	})
}

func TestHandler_GetFileTree(t *testing.T) {
	t.Run("success - root directory", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		expectedFileTree := &registryv1.GetFileTreeResponse{
			Nodes: []*registryv1.FileTreeNode{
				{
					Name: "README.md",
					Path: "README.md",
					Type: registryv1.NodeType_NODE_TYPE_FILE,
				},
				{
					Name: "src",
					Path: "src",
					Type: registryv1.NodeType_NODE_TYPE_DIRECTORY,
					Children: []*registryv1.FileTreeNode{
						{
							Name: "main.go",
							Path: "src/main.go",
							Type: registryv1.NodeType_NODE_TYPE_FILE,
						},
					},
				},
			},
		}

		mockService.EXPECT().
			GetFileTree(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.GetFileTreeRequest) (*registryv1.GetFileTreeResponse, error) {
				assert.Equal(t, "test-repo-id", req.GetId())
				assert.False(t, req.GetPath() != "")
				return expectedFileTree, nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetFileTree(context.Background(), connect.NewRequest(&registryv1.GetFileTreeRequest{
			Id: "test-repo-id",
		}))
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Msg.GetNodes(), 2)
		assert.Equal(t, "README.md", resp.Msg.GetNodes()[0].GetName())
		assert.Equal(t, registryv1.NodeType_NODE_TYPE_FILE, resp.Msg.GetNodes()[0].GetType())
		assert.Equal(t, "src", resp.Msg.GetNodes()[1].GetName())
		assert.Equal(t, registryv1.NodeType_NODE_TYPE_DIRECTORY, resp.Msg.GetNodes()[1].GetType())
		assert.Len(t, resp.Msg.GetNodes()[1].GetChildren(), 1)
	})

	t.Run("success - subdirectory", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		expectedFileTree := &registryv1.GetFileTreeResponse{
			Nodes: []*registryv1.FileTreeNode{
				{
					Name: "main.go",
					Path: "src/main.go",
					Type: registryv1.NodeType_NODE_TYPE_FILE,
				},
			},
		}

		mockService.EXPECT().
			GetFileTree(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.GetFileTreeRequest) (*registryv1.GetFileTreeResponse, error) {
				assert.Equal(t, "test-repo-id", req.GetId())
				assert.True(t, req.GetPath() != "")
				assert.Equal(t, "src", req.GetPath())
				return expectedFileTree, nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		subPath := "src"
		resp, err := client.GetFileTree(context.Background(), connect.NewRequest(&registryv1.GetFileTreeRequest{
			Id:   "test-repo-id",
			Path: &subPath,
		}))
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.Msg.GetNodes(), 1)
		assert.Equal(t, "main.go", resp.Msg.GetNodes()[0].GetName())
	})

	t.Run("service error - repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetFileTree(gomock.Any(), gomock.Any()).
			Return(nil, ErrRepositoryNotFound)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetFileTree(context.Background(), connect.NewRequest(&registryv1.GetFileTreeRequest{
			Id: "non-existent-repo",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeNotFound, connectErr.Code())
	})
}

func TestHandler_GetFilePreview(t *testing.T) {
	t.Run("success - text file", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		expectedFilePreview := &registryv1.GetFilePreviewResponse{
			Content: "package main\n\nfunc main() {\n\tfmt.Println(\"Hello, World!\")\n}",
		}

		mockService.EXPECT().
			GetFilePreview(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.GetFilePreviewRequest) (*registryv1.GetFilePreviewResponse, error) {
				assert.Equal(t, "test-repo-id", req.GetId())
				assert.Equal(t, "main.go", req.GetPath())
				return expectedFilePreview, nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetFilePreview(context.Background(), connect.NewRequest(&registryv1.GetFilePreviewRequest{
			Id:   "test-repo-id",
			Path: "main.go",
		}))
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "package main\n\nfunc main() {\n\tfmt.Println(\"Hello, World!\")\n}", resp.Msg.GetContent())
	})

	t.Run("success - file in subdirectory", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		expectedFilePreview := &registryv1.GetFilePreviewResponse{
			Content: "# Test README\n\nThis is a test file.",
		}

		mockService.EXPECT().
			GetFilePreview(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.GetFilePreviewRequest) (*registryv1.GetFilePreviewResponse, error) {
				assert.Equal(t, "test-repo-id", req.GetId())
				assert.Equal(t, "docs/README.md", req.GetPath())
				return expectedFilePreview, nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetFilePreview(context.Background(), connect.NewRequest(&registryv1.GetFilePreviewRequest{
			Id:   "test-repo-id",
			Path: "docs/README.md",
		}))
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "# Test README\n\nThis is a test file.", resp.Msg.GetContent())
	})

	t.Run("success - empty file", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		expectedFilePreview := &registryv1.GetFilePreviewResponse{
			Content: "",
		}

		mockService.EXPECT().
			GetFilePreview(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.GetFilePreviewRequest) (*registryv1.GetFilePreviewResponse, error) {
				assert.Equal(t, "test-repo-id", req.GetId())
				assert.Equal(t, "empty.txt", req.GetPath())
				return expectedFilePreview, nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetFilePreview(context.Background(), connect.NewRequest(&registryv1.GetFilePreviewRequest{
			Id:   "test-repo-id",
			Path: "empty.txt",
		}))
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Empty(t, resp.Msg.GetContent())
	})

	t.Run("service error - repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetFilePreview(gomock.Any(), gomock.Any()).
			Return(nil, ErrRepositoryNotFound)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetFilePreview(context.Background(), connect.NewRequest(&registryv1.GetFilePreviewRequest{
			Id:   "non-existent-repo",
			Path: "main.go",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeNotFound, connectErr.Code())
	})

	t.Run("service error - file not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetFilePreview(gomock.Any(), gomock.Any()).
			Return(nil, connect.NewError(connect.CodeNotFound, errors.New("file not found")))

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetFilePreview(context.Background(), connect.NewRequest(&registryv1.GetFilePreviewRequest{
			Id:   "test-repo-id",
			Path: "nonexistent.go",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeNotFound, connectErr.Code())
	})

	t.Run("service error - permission denied", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetFilePreview(gomock.Any(), gomock.Any()).
			Return(nil, connect.NewError(connect.CodePermissionDenied, errors.New("you are not a member of this organization")))

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetFilePreview(context.Background(), connect.NewRequest(&registryv1.GetFilePreviewRequest{
			Id:   "test-repo-id",
			Path: "main.go",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodePermissionDenied, connectErr.Code())
	})

	t.Run("service error - internal error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetFilePreview(gomock.Any(), gomock.Any()).
			Return(nil, connect.NewError(connect.CodeInternal, errors.New("git error")))

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetFilePreview(context.Background(), connect.NewRequest(&registryv1.GetFilePreviewRequest{
			Id:   "test-repo-id",
			Path: "main.go",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeInternal, connectErr.Code())
	})

	t.Run("success - file with unicode and special characters", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		specialContent := "Unicode: 你好 🚀\nTabs:\t\ttabs\nNewlines:\n\nSpaces:   multiple"
		expectedFilePreview := &registryv1.GetFilePreviewResponse{
			Content: specialContent,
		}

		mockService.EXPECT().
			GetFilePreview(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.GetFilePreviewRequest) (*registryv1.GetFilePreviewResponse, error) {
				assert.Equal(t, "test-repo-id", req.GetId())
				assert.Equal(t, "special.txt", req.GetPath())
				return expectedFilePreview, nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetFilePreview(context.Background(), connect.NewRequest(&registryv1.GetFilePreviewRequest{
			Id:   "test-repo-id",
			Path: "special.txt",
		}))
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, specialContent, resp.Msg.GetContent())
	})
}

func TestHandler_UpdateSdkPreferences(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			UpdateSdkPreferences(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.UpdateSdkPreferencesRequest) error {
				assert.Equal(t, "test-repo-id", req.GetId())
				return nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.UpdateSdkPreferences(context.Background(), connect.NewRequest(&registryv1.UpdateSdkPreferencesRequest{
			Id: "test-repo-id",
			SdkPreferences: []*registryv1.SdkPreference{
				{
					Sdk:    registryv1.SDK_SDK_GO_PROTOBUF,
					Status: true,
				},
			},
		}))
		require.NoError(t, err)
	})

	t.Run("service error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			UpdateSdkPreferences(gomock.Any(), gomock.Any()).
			Return(connect.NewError(connect.CodeNotFound, errors.New("repository not found")))

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.UpdateSdkPreferences(context.Background(), connect.NewRequest(&registryv1.UpdateSdkPreferencesRequest{
			Id: "nonexistent-repo-id",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeNotFound, connectErr.Code())
	})
}

func TestHandler_GetRecentCommit(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		expectedCommit := &registryv1.Commit{
			Id:      "abc123",
			Message: "Recent commit",
			User: &registryv1.Commit_User{
				Id:       "user@example.com",
				Username: "Test User",
			},
		}

		mockService.EXPECT().
			GetRecentCommit(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *registryv1.GetRecentCommitRequest) (*registryv1.Commit, error) {
				assert.Equal(t, "test-repo-id", req.GetRepositoryId())
				return expectedCommit, nil
			})

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		resp, err := client.GetRecentCommit(context.Background(), connect.NewRequest(&registryv1.GetRecentCommitRequest{
			RepositoryId: "test-repo-id",
		}))
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "abc123", resp.Msg.GetId())
		assert.Equal(t, "Recent commit", resp.Msg.GetMessage())
	})

	t.Run("service error - repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockService.EXPECT().
			GetRecentCommit(gomock.Any(), gomock.Any()).
			Return(nil, ErrRepositoryNotFound)

		h := NewHandler(mockService, mockRepository)
		mux := http.NewServeMux()
		path, handler := h.RegisterRoutes()
		mux.Handle(path, handler)

		server := httptest.NewServer(mux)
		defer server.Close()

		client := registryv1connect.NewRegistryServiceClient(
			http.DefaultClient,
			server.URL,
		)

		_, err := client.GetRecentCommit(context.Background(), connect.NewRequest(&registryv1.GetRecentCommitRequest{
			RepositoryId: "non-existent-repo",
		}))
		require.Error(t, err)

		var connectErr *connect.Error
		require.True(t, errors.As(err, &connectErr))
		assert.Equal(t, connect.CodeNotFound, connectErr.Code())
	})
}

func TestNewSdkHttpHandler(t *testing.T) {
	t.Run("creates handler with sdk repos path", func(t *testing.T) {
		h := NewSdkHttpHandler("/sdk/repos")
		require.NotNil(t, h)
		assert.Equal(t, "/sdk/repos", h.sdkReposPath)
	})
}

func TestNewSdkSshHandler(t *testing.T) {
	t.Run("creates handler with sdk repos path", func(t *testing.T) {
		h := NewSdkSshHandler("/sdk/repos")
		require.NotNil(t, h)
		assert.Equal(t, "/sdk/repos", h.sdkReposPath)
	})
}

func TestIsValidPathComponent(t *testing.T) {
	tests := []struct {
		name      string
		component string
		want      bool
	}{
		{
			name:      "valid component",
			component: "valid-name",
			want:      true,
		},
		{
			name:      "contains ..",
			component: "../invalid",
			want:      false,
		},
		{
			name:      "absolute path",
			component: "/absolute/path",
			want:      false,
		},
		{
			name:      "contains slash",
			component: "path/with/slash",
			want:      false,
		},
		{
			name:      "contains backslash",
			component: "path\\with\\backslash",
			want:      false,
		},
		{
			name:      "cleaned path differs",
			component: "path/../other",
			want:      false,
		},
		{
			name:      "current directory",
			component: ".",
			want:      false,
		},
		{
			name:      "empty string",
			component: "",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isValidPathComponent(tt.component)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseSdkPath(t *testing.T) {
	tests := []struct {
		name           string
		path           string
		wantOrgId      string
		wantRepoId     string
		wantCommitHash string
		wantSdkType    string
		wantSubPath    string
		wantOk         bool
	}{
		{
			name:           "valid 4-part path with subpath",
			path:           "org-1/repo-1/commit-1/go-connectrpc/info/refs",
			wantOrgId:      "org-1",
			wantRepoId:     "repo-1",
			wantCommitHash: "commit-1",
			wantSdkType:    "go-connectrpc",
			wantSubPath:    "info/refs",
			wantOk:         true,
		},
		{
			name:           "valid 4-part path without subpath",
			path:           "org-1/repo-1/commit-1/go-connectrpc",
			wantOrgId:      "org-1",
			wantRepoId:     "repo-1",
			wantCommitHash: "commit-1",
			wantSdkType:    "go-connectrpc",
			wantSubPath:    "",
			wantOk:         true,
		},
		{
			name:           "valid 3-part path with subpath",
			path:           "org-1/repo-1/go-connectrpc/info/refs",
			wantOrgId:      "org-1",
			wantRepoId:     "repo-1",
			wantCommitHash: "",
			wantSdkType:    "go-connectrpc",
			wantSubPath:    "info/refs",
			wantOk:         true,
		},
		{
			name:   "invalid path too short",
			path:   "org-1/repo-1",
			wantOk: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orgId, repoId, commitHash, sdkType, subPath, ok := parseSdkPath(tt.path)
			assert.Equal(t, tt.wantOk, ok)
			if ok {
				assert.Equal(t, tt.wantOrgId, orgId)
				assert.Equal(t, tt.wantRepoId, repoId)
				assert.Equal(t, tt.wantCommitHash, commitHash)
				assert.Equal(t, tt.wantSdkType, sdkType)
				assert.Equal(t, tt.wantSubPath, subPath)
			}
		})
	}
}

func TestSdkHttpHandler_ServeHTTP(t *testing.T) {
	t.Run("returns HTML for go-get request", func(t *testing.T) {
		tempDir := t.TempDir()
		orgId := "org-1"
		repoId := "repo-1"
		commitHash := "commit-1"
		sdkType := "go-connectrpc"

		gitDir := filepath.Join(tempDir, orgId, repoId, commitHash, sdkType, ".git")
		require.NoError(t, os.MkdirAll(gitDir, 0755))

		h := NewSdkHttpHandler(tempDir)
		req := httptest.NewRequest(http.MethodGet, "/sdk/org-1/repo-1/commit-1/go-connectrpc?go-get=1", nil)
		req.Host = "127.0.0.1:8080"
		rec := httptest.NewRecorder()

		h.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Equal(t, "text/html; charset=utf-8", res.Header.Get("Content-Type"))

		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		bodyStr := string(body)

		assert.Contains(t, bodyStr, `meta name="go-import"`)
		assert.Contains(t, bodyStr, `content="127.0.0.1/sdk/org-1/repo-1/commit-1/go-connectrpc git http://127.0.0.1:8080/sdk/org-1/repo-1/commit-1/go-connectrpc"`)
	})

	t.Run("advertises SDK repository root for nested Go packages", func(t *testing.T) {
		tempDir := t.TempDir()
		gitDir := filepath.Join(tempDir, "org-1", "repo-1", "commit-1", "go-connectrpc", ".git")
		require.NoError(t, os.MkdirAll(gitDir, 0o755))

		h := NewSdkHttpHandler(tempDir)
		req := httptest.NewRequest(http.MethodGet, "/sdk/org-1/repo-1/commit-1/go-connectrpc/example/v1?go-get=1", nil)
		req.Host = "127.0.0.1:8080"
		rec := httptest.NewRecorder()

		h.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusOK, res.StatusCode)
		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		bodyStr := string(body)

		assert.Contains(t, bodyStr, `content="127.0.0.1/sdk/org-1/repo-1/commit-1/go-connectrpc git http://127.0.0.1:8080/sdk/org-1/repo-1/commit-1/go-connectrpc"`)
		assert.NotContains(t, bodyStr, "/example/v1")
	})

	t.Run("advertises SDK repository root for legacy 3-part nested Go packages", func(t *testing.T) {
		tempDir := t.TempDir()
		gitDir := filepath.Join(tempDir, "org-1", "repo-1", "go-protobuf", ".git")
		require.NoError(t, os.MkdirAll(gitDir, 0o755))

		h := NewSdkHttpHandler(tempDir)
		req := httptest.NewRequest(http.MethodGet, "/sdk/org-1/repo-1/go-protobuf/example/v1?go-get=1", nil)
		req.Host = "registry.example.com"
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()

		h.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusOK, res.StatusCode)
		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		bodyStr := string(body)

		assert.Contains(t, bodyStr, `content="registry.example.com/sdk/org-1/repo-1/go-protobuf git https://registry.example.com/sdk/org-1/repo-1/go-protobuf"`)
		assert.NotContains(t, bodyStr, "/example/v1")
	})

	t.Run("returns 404 when git repo does not exist", func(t *testing.T) {
		tempDir := t.TempDir()
		h := NewSdkHttpHandler(tempDir)
		req := httptest.NewRequest(http.MethodGet, "/sdk/org-1/repo-1/commit-1/go-connectrpc?go-get=1", nil)
		rec := httptest.NewRecorder()

		h.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusNotFound, res.StatusCode)
	})
}

func TestDocumentationHttpHandler(t *testing.T) {
	t.Run("requires auth", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		handler := NewDocumentationHttpHandler(mockService, mockRepository, []byte("secret"), t.TempDir())

		req := httptest.NewRequest(http.MethodGet, "/docs/org/repo/commit", nil)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		res := rec.Result()
		require.Equal(t, http.StatusUnauthorized, res.StatusCode)
		assert.Equal(t, `Bearer realm="Documentation"`, res.Header.Get("WWW-Authenticate"))
	})

	t.Run("invalid path", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		handler := NewDocumentationHttpHandler(mockService, mockRepository, []byte("secret"), t.TempDir())

		req := httptest.NewRequest(http.MethodGet, "/docs/org/repo", nil)
		req.Header.Set("Authorization", bearerToken(t, "secret", "user-1"))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusBadRequest, res.StatusCode)
	})

	t.Run("invalid path component", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		handler := NewDocumentationHttpHandler(mockService, mockRepository, []byte("secret"), t.TempDir())

		req := httptest.NewRequest(http.MethodGet, "/docs/org/repo/../../etc", nil)
		req.Header.Set("Authorization", bearerToken(t, "secret", "user-1"))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusBadRequest, res.StatusCode)
	})

	t.Run("repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockRepository.EXPECT().
			GetRepositoryById(gomock.Any(), "repo-1").
			Return(nil, errors.New("not found"))

		handler := NewDocumentationHttpHandler(mockService, mockRepository, []byte("secret"), t.TempDir())

		req := httptest.NewRequest(http.MethodGet, "/docs/org-1/repo-1/commit-1", nil)
		req.Header.Set("Authorization", bearerToken(t, "secret", "user-1"))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusNotFound, res.StatusCode)
	})

	t.Run("organization mismatch", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		mockRepository.EXPECT().
			GetRepositoryById(gomock.Any(), "repo-1").
			Return(&RepositoryDTO{Id: "repo-1", OrganizationId: "other-org"}, nil)

		handler := NewDocumentationHttpHandler(mockService, mockRepository, []byte("secret"), t.TempDir())

		req := httptest.NewRequest(http.MethodGet, "/docs/org-1/repo-1/commit-1", nil)
		req.Header.Set("Authorization", bearerToken(t, "secret", "user-1"))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusNotFound, res.StatusCode)
	})

	t.Run("access validation error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		repoPath := filepath.Join(DefaultReposPath, "repo-1")

		mockRepository.EXPECT().
			GetRepositoryById(gomock.Any(), "repo-1").
			Return(&RepositoryDTO{Id: "repo-1", OrganizationId: "org-1", Path: repoPath}, nil)
		mockService.EXPECT().
			ValidateSshAccess(gomock.Any(), "user-1", repoPath, SshOperationRead).
			Return(false, errors.New("validation error"))

		handler := NewDocumentationHttpHandler(mockService, mockRepository, []byte("secret"), t.TempDir())

		req := httptest.NewRequest(http.MethodGet, "/docs/org-1/repo-1/commit-1", nil)
		req.Header.Set("Authorization", bearerToken(t, "secret", "user-1"))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusInternalServerError, res.StatusCode)
	})

	t.Run("access denied", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		repoPath := filepath.Join(DefaultReposPath, "repo-1")

		mockRepository.EXPECT().
			GetRepositoryById(gomock.Any(), "repo-1").
			Return(&RepositoryDTO{Id: "repo-1", OrganizationId: "org-1", Path: repoPath}, nil)
		mockService.EXPECT().
			ValidateSshAccess(gomock.Any(), "user-1", repoPath, SshOperationRead).
			Return(false, nil)

		handler := NewDocumentationHttpHandler(mockService, mockRepository, []byte("secret"), t.TempDir())

		req := httptest.NewRequest(http.MethodGet, "/docs/org-1/repo-1/commit-1", nil)
		req.Header.Set("Authorization", bearerToken(t, "secret", "user-1"))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusForbidden, res.StatusCode)
	})

	t.Run("documentation not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		sdkPath := t.TempDir()
		repoPath := filepath.Join(DefaultReposPath, "repo-1")

		mockRepository.EXPECT().
			GetRepositoryById(gomock.Any(), "repo-1").
			Return(&RepositoryDTO{Id: "repo-1", OrganizationId: "org-1", Path: repoPath}, nil)
		mockService.EXPECT().
			ValidateSshAccess(gomock.Any(), "user-1", repoPath, SshOperationRead).
			Return(true, nil)

		handler := NewDocumentationHttpHandler(mockService, mockRepository, []byte("secret"), sdkPath)

		req := httptest.NewRequest(http.MethodGet, "/docs/org-1/repo-1/commit-1", nil)
		req.Header.Set("Authorization", bearerToken(t, "secret", "user-1"))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		res := rec.Result()
		assert.Equal(t, http.StatusNotFound, res.StatusCode)
	})

	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockService := NewMockService(ctrl)
		mockRepository := NewMockRepository(ctrl)

		sdkPath := t.TempDir()
		docDir := filepath.Join(sdkPath, "org-1", "repo-1", "commit-1", "docs")
		require.NoError(t, os.MkdirAll(docDir, 0o755))

		docPath := filepath.Join(docDir, "index.md")
		content := []byte("# Hello Docs")
		require.NoError(t, os.WriteFile(docPath, content, 0o644))

		repoPath := filepath.Join(DefaultReposPath, "repo-1")

		mockRepository.EXPECT().
			GetRepositoryById(gomock.Any(), "repo-1").
			Return(&RepositoryDTO{Id: "repo-1", OrganizationId: "org-1", Path: repoPath}, nil)
		mockService.EXPECT().
			ValidateSshAccess(gomock.Any(), "user-1", repoPath, SshOperationRead).
			Return(true, nil)

		handler := NewDocumentationHttpHandler(mockService, mockRepository, []byte("secret"), sdkPath)

		req := httptest.NewRequest(http.MethodGet, "/docs/org-1/repo-1/commit-1", nil)
		req.Header.Set("Authorization", bearerToken(t, "secret", "user-1"))

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		res := rec.Result()
		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Equal(t, "text/markdown; charset=utf-8", res.Header.Get("Content-Type"))
		assert.Equal(t, content, body)
	})
}

func bearerToken(t *testing.T, secret string, subject string) string {
	t.Helper()

	claims := &authentication.JwtClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: subject,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(secret))
	require.NoError(t, err)

	return "Bearer " + signed
}

func TestGetLatestCommitHash(t *testing.T) {
	t.Run("resolves unborn HEAD when main branch was pushed", func(t *testing.T) {
		bareDir := t.TempDir()
		workDir := t.TempDir()

		// Bare repo initialized with default master HEAD
		_, err := git.PlainInit(bareDir, true)
		require.NoError(t, err)

		// Client repo creates commit on main and pushes to bare
		runGit := func(dir string, args ...string) {
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "git %v failed: %s", args, string(out))
		}

		runGit(workDir, "init", "-b", "main")
		runGit(workDir, "config", "user.name", "Test")
		runGit(workDir, "config", "user.email", "test@test.com")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "foo.proto"), []byte("syntax = \"proto3\";"), 0o644))
		runGit(workDir, "add", ".")
		runGit(workDir, "commit", "-m", "initial")
		runGit(workDir, "push", bareDir, "main")

		// Verify HEAD was pointing to master before
		headBefore, err := os.ReadFile(filepath.Join(bareDir, "HEAD"))
		require.NoError(t, err)
		assert.Equal(t, "ref: refs/heads/master\n", string(headBefore))

		// getLatestCommitHash should resolve unborn HEAD, update it to main, and return the commit hash
		hash, err := getLatestCommitHash(bareDir)
		require.NoError(t, err)
		assert.NotEmpty(t, hash)

		// Verify HEAD now points to main
		headAfter, err := os.ReadFile(filepath.Join(bareDir, "HEAD"))
		require.NoError(t, err)
		assert.Equal(t, "ref: refs/heads/main\n", string(headAfter))
	})

	t.Run("returns error when repo has no commits", func(t *testing.T) {
		bareDir := t.TempDir()
		_, err := git.PlainInit(bareDir, true)
		require.NoError(t, err)

		_, err = getLatestCommitHash(bareDir)
		require.Error(t, err)
	})

	t.Run("does not replace HEAD that becomes valid before fallback repair acquires lock", func(t *testing.T) {
		bareDir := t.TempDir()
		workDir := t.TempDir()

		_, err := git.PlainInit(bareDir, true)
		require.NoError(t, err)

		runGit := func(dir string, args ...string) string {
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "git %v failed: %s", args, string(out))
			return strings.TrimSpace(string(out))
		}

		// Point bare HEAD at unborn release (neither main nor master, so fallback repair would
		// have picked main instead of preserving release).
		runGit(bareDir, "symbolic-ref", "HEAD", "refs/heads/release")

		// Push main first so refs/heads/main exists while HEAD (release) is still unborn.
		runGit(workDir, "init", "-b", "main")
		runGit(workDir, "config", "user.name", "Test")
		runGit(workDir, "config", "user.email", "test@test.com")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "main.proto"), []byte("syntax = \"proto3\";"), 0o644))
		runGit(workDir, "add", ".")
		runGit(workDir, "commit", "-m", "main commit")
		runGit(workDir, "push", bareDir, "main")

		// Hold the per-repo ref-update lock to simulate an in-flight push creating release
		// after getLatestCommitHash's initial unborn HEAD check.
		unlock := lockRepoRefUpdate(bareDir)
		unlocked := false
		defer func() {
			if !unlocked {
				unlock()
			}
		}()

		resultCh := make(chan struct {
			hash string
			err  error
		}, 1)
		go func() {
			h, e := getLatestCommitHash(bareDir)
			resultCh <- struct {
				hash string
				err  error
			}{hash: h, err: e}
		}()

		// While the lock is held, create and push release so HEAD resolves to release.
		runGit(workDir, "checkout", "-b", "release")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "release.proto"), []byte("syntax = \"proto3\";"), 0o644))
		runGit(workDir, "add", ".")
		runGit(workDir, "commit", "-m", "release commit")
		releaseHash := runGit(workDir, "rev-parse", "HEAD")
		runGit(workDir, "push", bareDir, "release")

		unlocked = true
		unlock()

		res := <-resultCh
		require.NoError(t, res.err)
		assert.Equal(t, releaseHash, res.hash)

		headAfter, err := os.ReadFile(filepath.Join(bareDir, "HEAD"))
		require.NoError(t, err)
		assert.Equal(t, "ref: refs/heads/release\n", string(headAfter))
	})
}

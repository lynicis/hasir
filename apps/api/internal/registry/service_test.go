package registry

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"hasir/api/pkg/authentication"
	"hasir/api/pkg/authorization"
	"hasir/api/pkg/config"
	"hasir/api/pkg/proto"
	"hasir/api/pkg/sdkgenerator"
	registryv1 "hasir/proto/gen/go/registry/v1"
	"hasir/proto/gen/go/shared"
)

func initGitRepoWithEmptyCommit(t *testing.T, repoPath string) string {
	t.Helper()

	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@test.com"},
		{"git", "config", "user.name", "Test"},
		{"git", "commit", "--allow-empty", "-m", "initial"},
	}

	for _, args := range cmds {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "command %v failed: %s", args, string(out))
	}

	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = repoPath
	out, err := cmd.Output()
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
}

func initGitRepoWithProtoFile(t *testing.T, repoPath string) string {
	t.Helper()

	protoFile := filepath.Join(repoPath, "test.proto")
	require.NoError(t, os.WriteFile(protoFile, []byte("syntax = \"proto3\";"), 0o644))

	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@test.com"},
		{"git", "config", "user.name", "Test"},
		{"git", "add", "."},
		{"git", "commit", "-m", "add proto file"},
	}

	for _, args := range cmds {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "command %v failed: %s", args, string(out))
	}

	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = repoPath
	out, err := cmd.Output()
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
}

func TestNewService(t *testing.T) {
	t.Run("default root path", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := NewService(mockRepo, mockOrgRepo, nil, nil)
		concrete, ok := svc.(*service)
		require.True(t, ok, "NewService should return *service")
		assert.Equal(t, DefaultReposPath, concrete.rootPath)
	})
}

func testAuthInterceptor(userID string) context.Context {
	return context.WithValue(context.Background(), authentication.UserIDKey, userID)
}

func TestService_CreateRepository(t *testing.T) {
	t.Run("success with default visibility (private)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)
		tmpDir := t.TempDir()

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoName = "my-repo"
		const orgID = "org-123"
		const userID = "test-user-id"
		ctx := testAuthInterceptor(userID)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			CreateRepository(ctx, gomock.Any()).
			DoAndReturn(func(_ context.Context, repo *RepositoryDTO) error {
				assert.Equal(t, repoName, repo.Name)
				assert.Equal(t, filepath.Join(tmpDir, repo.Id), repo.Path)
				assert.Equal(t, userID, repo.CreatedBy)
				assert.Equal(t, proto.VisibilityPrivate, repo.Visibility)
				assert.NotEmpty(t, repo.Id)
				return nil
			})

		err := svc.CreateRepository(ctx, &registryv1.CreateRepositoryRequest{
			Name:           repoName,
			OrganizationId: orgID,
		})
		require.NoError(t, err)

		dirs, err := os.ReadDir(tmpDir)
		require.NoError(t, err)
		assert.Len(t, dirs, 1)

		repoPath := filepath.Join(tmpDir, dirs[0].Name())
		assert.DirExists(t, repoPath)
		assert.FileExists(t, filepath.Join(repoPath, "HEAD"))
	})

	t.Run("success with explicit public visibility", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)
		tmpDir := t.TempDir()

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoName = "public-repo"
		const orgID = "org-123"
		const userID = "test-user-id"
		ctx := testAuthInterceptor(userID)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			CreateRepository(ctx, gomock.Any()).
			DoAndReturn(func(_ context.Context, repo *RepositoryDTO) error {
				assert.Equal(t, repoName, repo.Name)
				assert.Equal(t, filepath.Join(tmpDir, repo.Id), repo.Path)
				assert.Equal(t, userID, repo.CreatedBy)
				assert.Equal(t, proto.VisibilityPublic, repo.Visibility)
				assert.NotEmpty(t, repo.Id)
				return nil
			})

		err := svc.CreateRepository(ctx, &registryv1.CreateRepositoryRequest{
			Name:           repoName,
			OrganizationId: orgID,
			Visibility:     shared.Visibility_VISIBILITY_PUBLIC,
		})
		require.NoError(t, err)
	})

	t.Run("database save error rolls back git directory", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)
		tmpDir := t.TempDir()

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoName = "my-repo"
		const orgID = "org-123"
		const userID = "test-user-id"
		ctx := testAuthInterceptor(userID)
		dbErr := errors.New("failed to save repository to database")

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			CreateRepository(ctx, gomock.Any()).
			Return(dbErr)

		err := svc.CreateRepository(ctx, &registryv1.CreateRepositoryRequest{
			Name:           repoName,
			OrganizationId: orgID,
		})
		require.ErrorContains(t, err, "failed to save repository to database")

		dirs, err := os.ReadDir(tmpDir)
		require.NoError(t, err)
		assert.Empty(t, dirs)
	})
}

func TestService_GetRepository(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoID = "repo-123"
		const orgID = "org-123"
		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:               repoID,
				Name:             "test-repo",
				Slug:             "original-repo",
				OrganizationSlug: "test-org",
				OrganizationId:   orgID,
				Visibility:       proto.VisibilityPrivate,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleReader, nil)

		sdkPrefs := []SdkPreferencesDTO{
			{
				Id:           "pref-1",
				RepositoryId: repoID,
				Sdk:          SdkGoConnectRpc,
				Status:       true,
			},
		}

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return(sdkPrefs, nil)

		repo, err := svc.GetRepository(ctx, &registryv1.GetRepositoryRequest{
			Id: repoID,
		})
		assert.NoError(t, err)
		assert.NotNil(t, repo)
		assert.Equal(t, repoID, repo.GetId())
		assert.Equal(t, "test-repo", repo.GetName())
		assert.Equal(t, orgID, repo.GetOrganizationId())
		assert.Equal(t, "original-repo", repo.GetSlug())
		assert.Equal(t, "test-org", repo.GetOrganizationSlug())
		assert.Equal(t, shared.Visibility_VISIBILITY_PRIVATE, repo.GetVisibility())
		assert.Len(t, repo.GetSdkPreferences(), 1)
		assert.Equal(t, registryv1.SDK_SDK_GO_CONNECTRPC, repo.GetSdkPreferences()[0].GetSdk())
		assert.True(t, repo.GetSdkPreferences()[0].GetStatus())
	})

	t.Run("repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoID = "nonexistent-repo"
		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(nil, ErrRepositoryNotFound)

		repo, err := svc.GetRepository(ctx, &registryv1.GetRepositoryRequest{
			Id: repoID,
		})
		assert.Error(t, err)
		assert.Nil(t, repo)
		assert.ErrorContains(t, err, "repository not found")
	})

	t.Run("user not member of organization", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoID = "repo-123"
		const orgID = "org-123"
		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Visibility:     proto.VisibilityPrivate,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return("", authorization.ErrMemberNotFound)

		repo, err := svc.GetRepository(ctx, &registryv1.GetRepositoryRequest{
			Id: repoID,
		})
		assert.Error(t, err)
		assert.Nil(t, repo)
		assert.ErrorContains(t, err, "you are not a member of this organization")
	})

	t.Run("missing user ID in context", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoID = "repo-123"
		const orgID = "org-123"
		ctx := context.Background()

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Visibility:     proto.VisibilityPrivate,
			}, nil)

		repo, err := svc.GetRepository(ctx, &registryv1.GetRepositoryRequest{
			Id: repoID,
		})
		assert.Error(t, err)
		assert.Nil(t, repo)
		assert.ErrorContains(t, err, "user not authenticated")
	})
}

func TestService_UpdateRepository(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	t.Run("success", func(t *testing.T) {
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoID = "repo-123"
		const repoName = "test-repo"
		const orgID = "org-123"
		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           repoName,
				OrganizationId: orgID,
				Visibility:     proto.VisibilityPrivate,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			UpdateRepository(ctx, gomock.Any()).
			Return(nil)

		err := svc.UpdateRepository(ctx, &registryv1.UpdateRepositoryRequest{
			Id:         repoID,
			Name:       repoName,
			Visibility: shared.Visibility_VISIBILITY_PRIVATE,
		})
		assert.NoError(t, err)
	})
}

func TestService_DeleteRepository(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)
		tmpDir := t.TempDir()

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		repoId := "test-repo-id"
		orgID := "org-123"
		userID := "user-123"
		repoPath := filepath.Join(tmpDir, repoId)
		repoName := "test-repo"
		ctx := testAuthInterceptor(userID)

		require.NoError(t, os.MkdirAll(repoPath, 0o755))

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoId).
			Return(&RepositoryDTO{
				Id:             repoId,
				Name:           repoName,
				Path:           repoPath,
				OrganizationId: orgID,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			DeleteRepository(ctx, repoId).
			Return(nil)

		err := svc.DeleteRepository(ctx, &registryv1.DeleteRepositoryRequest{
			RepositoryId: repoId,
		})

		assert.NoError(t, err)
		assert.NoDirExists(t, repoPath)
	})

	t.Run("repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		repoId := "nonexistent-repo-id"
		userID := "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoId).
			Return(nil, ErrRepositoryNotFound)

		err := svc.DeleteRepository(ctx, &registryv1.DeleteRepositoryRequest{
			RepositoryId: repoId,
		})
		require.Error(t, err)
		assert.ErrorContains(t, err, "repository not found")
	})

	t.Run("database delete error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)
		tmpDir := t.TempDir()

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		repoId := "test-repo-id"
		orgID := "org-123"
		userID := "user-123"
		repoPath := filepath.Join(tmpDir, repoId)
		repoName := "test-repo"
		ctx := testAuthInterceptor(userID)

		require.NoError(t, os.MkdirAll(repoPath, 0o755))

		dbErr := errors.New("database delete failed")

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoId).
			Return(&RepositoryDTO{
				Id:             repoId,
				Name:           repoName,
				Path:           repoPath,
				OrganizationId: orgID,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			DeleteRepository(ctx, repoId).
			Return(dbErr)

		err := svc.DeleteRepository(ctx, &registryv1.DeleteRepositoryRequest{
			RepositoryId: repoId,
		})
		require.Error(t, err)
		assert.ErrorContains(t, err, "database delete failed")
		assert.ErrorIs(t, err, dbErr)

		assert.DirExists(t, repoPath)
	})

	t.Run("filesystem removal failure returns error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)
		tmpDir := t.TempDir()

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		repoId := "test-repo-id"
		orgID := "org-123"
		userID := "user-123"
		repoPath := filepath.Join(tmpDir, repoId)
		repoName := "test-repo"
		ctx := testAuthInterceptor(userID)

		require.NoError(t, os.MkdirAll(repoPath, 0o755))

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoId).
			Return(&RepositoryDTO{
				Id:             repoId,
				Name:           repoName,
				Path:           repoPath,
				OrganizationId: orgID,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			DeleteRepository(ctx, repoId).
			Return(nil)

		testFile := filepath.Join(repoPath, "test-file")
		require.NoError(t, os.WriteFile(testFile, []byte("test"), 0o644))
		require.NoError(t, os.Chmod(repoPath, 0o444))

		err := svc.DeleteRepository(ctx, &registryv1.DeleteRepositoryRequest{
			RepositoryId: repoId,
		})

		require.Error(t, err)
		require.ErrorContains(t, err, "failed to remove repository directory")

		if _, err := os.Stat(repoPath); err == nil {
			require.NoError(t, os.Chmod(repoPath, 0o755))
		}
	})

	t.Run("GetRepositories returns repositories for authenticated user", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoriesByUserCount(ctx, userID).
			Return(2, nil)

		repos := &[]RepositoryDTO{
			{Id: "repo-1", Name: "first-repo", Slug: "original-first-repo", OrganizationSlug: "org-one", Visibility: proto.VisibilityPrivate},
			{Id: "repo-2", Name: "second-repo", Slug: "second-repo", OrganizationSlug: "org-two", Visibility: proto.VisibilityPublic},
		}

		mockRepo.EXPECT().
			GetRepositoriesByUser(ctx, userID, 1, 10).
			Return(repos, nil)

		sdkPrefsMap := map[string][]SdkPreferencesDTO{
			"repo-1": {
				{
					Id:           "pref-1",
					RepositoryId: "repo-1",
					Sdk:          SdkGoConnectRpc,
					Status:       true,
				},
			},
		}

		mockRepo.EXPECT().
			GetSdkPreferencesByRepositoryIds(ctx, []string{"repo-1", "repo-2"}).
			Return(sdkPrefsMap, nil)

		resp, err := svc.GetRepositories(ctx, nil, 1, 10)
		require.NoError(t, err)
		assert.Len(t, resp.GetRepositories(), 2)
		assert.Equal(t, "repo-1", resp.GetRepositories()[0].GetId())
		assert.Equal(t, "first-repo", resp.GetRepositories()[0].GetName())
		assert.Equal(t, "original-first-repo", resp.GetRepositories()[0].GetSlug())
		assert.Equal(t, "org-one", resp.GetRepositories()[0].GetOrganizationSlug())
		assert.Len(t, resp.GetRepositories()[0].GetSdkPreferences(), 1)
		assert.Equal(t, "repo-2", resp.GetRepositories()[1].GetId())
		assert.Equal(t, "second-repo", resp.GetRepositories()[1].GetName())
		assert.Equal(t, "second-repo", resp.GetRepositories()[1].GetSlug())
		assert.Equal(t, "org-two", resp.GetRepositories()[1].GetOrganizationSlug())
		assert.Len(t, resp.GetRepositories()[1].GetSdkPreferences(), 0)
	})
}

func TestService_GetCommits(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"
		repoPath := filepath.Join("./repos", repoID)

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleReader, nil)

		expectedCommits := []*registryv1.Commit{
			{
				Id:      "abc123",
				Message: "Initial commit",
				User: &registryv1.Commit_User{
					Id:       "user@example.com",
					Username: "Test User",
				},
			},
		}

		mockRepo.EXPECT().
			GetCommits(ctx, repoPath, 1, 10).
			Return(expectedCommits, 1, nil)

		req := &registryv1.GetCommitsRequest{Id: repoID}
		resp, err := svc.GetCommits(ctx, req)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.GetCommits(), 1)
		assert.Equal(t, "abc123", resp.GetCommits()[0].GetId())
		assert.Equal(t, int32(1), resp.GetTotalPage())
		assert.Equal(t, int32(0), resp.GetNextPage())
	})

	t.Run("repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, "non-existent").
			Return(nil, errors.New("repository not found"))

		req := &registryv1.GetCommitsRequest{Id: "non-existent"}
		_, err := svc.GetCommits(ctx, req)

		require.Error(t, err)
	})

	t.Run("user not member of organization", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           "./repos/repo-123",
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return("", errors.New("user is not a member"))

		req := &registryv1.GetCommitsRequest{Id: repoID}
		_, err := svc.GetCommits(ctx, req)

		require.Error(t, err)
	})

	t.Run("success with pagination", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"
		repoPath := filepath.Join("./repos", repoID)

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleReader, nil)

		expectedCommits := []*registryv1.Commit{
			{
				Id:      "commit-1",
				Message: "First commit",
				User: &registryv1.Commit_User{
					Id:       "user1@example.com",
					Username: "User 1",
				},
			},
			{
				Id:      "commit-2",
				Message: "Second commit",
				User: &registryv1.Commit_User{
					Id:       "user2@example.com",
					Username: "User 2",
				},
			},
		}

		mockRepo.EXPECT().
			GetCommits(ctx, repoPath, 2, 5).
			Return(expectedCommits, 12, nil)

		req := &registryv1.GetCommitsRequest{
			Id: repoID,
			Pagination: &shared.Pagination{
				Page:      2,
				PageLimit: 5,
			},
		}
		resp, err := svc.GetCommits(ctx, req)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.GetCommits(), 2)
		assert.Equal(t, int32(3), resp.GetTotalPage()) // 12 commits / 5 per page = 3 pages
		assert.Equal(t, int32(3), resp.GetNextPage())  // page 2 < total pages, so next is 3
	})
}

func TestService_GetFileTree(t *testing.T) {
	t.Run("success - root directory", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"
		repoPath := filepath.Join("./repos", repoID)

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleReader, nil)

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
				},
			},
		}

		mockRepo.EXPECT().
			GetFileTree(ctx, repoPath, (*string)(nil)).
			Return(expectedFileTree, nil)

		req := &registryv1.GetFileTreeRequest{Id: repoID}
		resp, err := svc.GetFileTree(ctx, req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.GetNodes(), 2)
		assert.Equal(t, "README.md", resp.GetNodes()[0].GetName())
		assert.Equal(t, "src", resp.GetNodes()[1].GetName())
	})

	t.Run("success - subdirectory", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"
		repoPath := filepath.Join("./repos", repoID)
		subPath := "src"

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleReader, nil)

		expectedFileTree := &registryv1.GetFileTreeResponse{
			Nodes: []*registryv1.FileTreeNode{
				{
					Name: "main.go",
					Path: "src/main.go",
					Type: registryv1.NodeType_NODE_TYPE_FILE,
				},
			},
		}

		mockRepo.EXPECT().
			GetFileTree(ctx, repoPath, &subPath).
			Return(expectedFileTree, nil)

		req := &registryv1.GetFileTreeRequest{
			Id:   repoID,
			Path: &subPath,
		}
		resp, err := svc.GetFileTree(ctx, req)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.GetNodes(), 1)
		assert.Equal(t, "main.go", resp.GetNodes()[0].GetName())
	})

	t.Run("repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, "non-existent").
			Return(nil, errors.New("repository not found"))

		req := &registryv1.GetFileTreeRequest{Id: "non-existent"}
		_, err := svc.GetFileTree(ctx, req)

		require.Error(t, err)
	})

	t.Run("user not member of organization", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           "./repos/repo-123",
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return("", errors.New("user is not a member"))

		req := &registryv1.GetFileTreeRequest{Id: repoID}
		_, err := svc.GetFileTree(ctx, req)

		require.Error(t, err)
	})
}

func TestService_GetFilePreview(t *testing.T) {
	t.Run("success - text file", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"
		const filePath = "README.md"
		repoPath := filepath.Join("./repos", repoID)

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleReader, nil)

		expectedPreview := &registryv1.GetFilePreviewResponse{
			Content:  "# Test Repository\n\nThis is a test.",
			MimeType: "text/markdown",
			Size:     35,
		}

		mockRepo.EXPECT().
			GetFilePreview(ctx, repoPath, filePath).
			Return(expectedPreview, nil)

		req := &registryv1.GetFilePreviewRequest{
			Id:   repoID,
			Path: filePath,
		}
		resp, err := svc.GetFilePreview(ctx, req)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, expectedPreview.GetContent(), resp.GetContent())
		assert.Equal(t, expectedPreview.GetMimeType(), resp.GetMimeType())
		assert.Equal(t, expectedPreview.GetSize(), resp.GetSize())
	})

	t.Run("success - go file", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"
		const filePath = "main.go"
		repoPath := filepath.Join("./repos", repoID)

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleReader, nil)

		expectedPreview := &registryv1.GetFilePreviewResponse{
			Content:  "package main\n\nfunc main() {}",
			MimeType: "text/x-go",
			Size:     30,
		}

		mockRepo.EXPECT().
			GetFilePreview(ctx, repoPath, filePath).
			Return(expectedPreview, nil)

		req := &registryv1.GetFilePreviewRequest{
			Id:   repoID,
			Path: filePath,
		}
		resp, err := svc.GetFilePreview(ctx, req)

		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, expectedPreview.GetContent(), resp.GetContent())
		assert.Equal(t, expectedPreview.GetMimeType(), resp.GetMimeType())
	})

	t.Run("repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, "non-existent").
			Return(nil, errors.New("repository not found"))

		req := &registryv1.GetFilePreviewRequest{
			Id:   "non-existent",
			Path: "README.md",
		}
		_, err := svc.GetFilePreview(ctx, req)

		require.Error(t, err)
	})

	t.Run("user not member of organization", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           "./repos/repo-123",
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return("", errors.New("user is not a member"))

		req := &registryv1.GetFilePreviewRequest{
			Id:   repoID,
			Path: "README.md",
		}
		_, err := svc.GetFilePreview(ctx, req)

		require.Error(t, err)
	})

	t.Run("file not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const userID = "user-123"
		const orgID = "org-123"
		const repoID = "repo-123"
		const filePath = "nonexistent.txt"
		repoPath := filepath.Join("./repos", repoID)

		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleReader, nil)

		mockRepo.EXPECT().
			GetFilePreview(ctx, repoPath, filePath).
			Return(nil, errors.New("file not found in repository"))

		req := &registryv1.GetFilePreviewRequest{
			Id:   repoID,
			Path: filePath,
		}
		_, err := svc.GetFilePreview(ctx, req)

		require.Error(t, err)
		assert.ErrorContains(t, err, "file not found")
	})
}

func TestService_TriggerSdkGeneration(t *testing.T) {
	t.Run("success - enqueues jobs for enabled SDK preferences", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		repoID := "repo-123"
		commitHash := "abc123def456"

		sdkPreferences := []SdkPreferencesDTO{
			{
				Id:           uuid.NewString(),
				RepositoryId: repoID,
				Sdk:          SdkGoProtobuf,
				Status:       true,
			},
			{
				Id:           uuid.NewString(),
				RepositoryId: repoID,
				Sdk:          SdkGoConnectRpc,
				Status:       true,
			},
			{
				Id:           uuid.NewString(),
				RepositoryId: repoID,
				Sdk:          SdkGoGrpc,
				Status:       false,
			},
		}

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				ManagedByBuf:   false,
				OrganizationId: "org-123",
			}, nil)

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return(sdkPreferences, nil)

		mockQueue.EXPECT().
			EnqueueSdkGenerationJobs(ctx, gomock.Any()).
			DoAndReturn(func(_ context.Context, jobs []*SdkGenerationJobDTO) error {
				assert.Len(t, jobs, 2)
				assert.Equal(t, repoID, jobs[0].RepositoryId)
				assert.Equal(t, commitHash, jobs[0].CommitHash)
				assert.Equal(t, SdkGenerationJobStatusPending, jobs[0].Status)
				assert.Equal(t, 0, jobs[0].Attempts)
				assert.Equal(t, 5, jobs[0].MaxAttempts)
				return nil
			})

		err := svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		assert.NoError(t, err)
	})

	t.Run("success - triggers async doc generation when no preferences (non-managed)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		sdkDir := t.TempDir()
		repoID := "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		commitHash := initGitRepoWithProtoFile(t, repoPath)

		runner := sdkgenerator.NewDefaultCommandRunner()
		svc := &service{
			repository:   mockRepo,
			sdkQueue:     mockQueue,
			rootPath:     tmpDir,
			sdkPath:      sdkDir,
			docGenerator: sdkgenerator.NewDocumentationGenerator(runner),
		}

		ctx := context.Background()
		orgID := "org-123"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				ManagedByBuf:   false,
				OrganizationId: orgID,
			}, nil)

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{}, nil)

		err := svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		require.NoError(t, err)

		docFilePath := filepath.Join(sdkDir, orgID, repoID, commitHash, "docs", "index.md")
		require.Eventually(t, func() bool {
			info, err := os.Stat(docFilePath)
			return err == nil && info.Size() > 0
		}, 10*time.Second, 25*time.Millisecond, "documentation index.md should be published")
	})

	t.Run("error - failed to get repository", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		repoID := "repo-123"
		commitHash := "abc123def456"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(nil, errors.New("repository database error"))

		err := svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "repository database error")
	})

	t.Run("error - failed to get SDK preferences", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		repoID := "repo-123"
		commitHash := "abc123def456"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				ManagedByBuf:   false,
				OrganizationId: "org-123",
			}, nil)

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return(nil, errors.New("database error"))

		err := svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		require.Error(t, err)
	})

	t.Run("success - queue not configured", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)

		svc := &service{
			repository: mockRepo,
			sdkQueue:   nil,
		}

		ctx := context.Background()
		repoID := "repo-123"
		commitHash := "abc123def456"

		err := svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		require.NoError(t, err)
	})

	t.Run("success - triggers async doc generation when no preferences (managed by buf)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		sdkDir := t.TempDir()
		repoID := "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		commitHash := initGitRepoWithProtoFile(t, repoPath)

		plugin, err := exec.LookPath("protoc-gen-doc")
		require.NoError(t, err)
		binary, err := os.ReadFile(plugin)
		require.NoError(t, err)
		manifest := filepath.Join(tmpDir, "checksums.json")
		require.NoError(t, os.WriteFile(manifest, fmt.Appendf(nil, `{"protoc-gen-doc":{"sha256":"%x"}}`, sha256.Sum256(binary)), 0o600))
		cache := t.TempDir()
		svc := NewService(mockRepo, nil, mockQueue, &config.Config{SdkGeneration: config.SdkGenerationConfig{
			OfflineMode: true, PluginChecksumsPath: manifest, OutputPath: sdkDir, CachePath: cache,
		}}).(*service)
		svc.rootPath = tmpDir

		ctx := context.Background()
		orgID := "org-123"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				ManagedByBuf:   true,
				OrganizationId: orgID,
			}, nil)

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{}, nil)

		err = svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		require.NoError(t, err)

		docFilePath := filepath.Join(sdkDir, orgID, repoID, commitHash, "docs", "index.md")
		require.Eventually(t, func() bool {
			info, err := os.Stat(docFilePath)
			return err == nil && info.Size() > 0
		}, 10*time.Second, 25*time.Millisecond, "documentation index.md should be published")
		require.DirExists(t, filepath.Join(cache, orgID))
	})
}

func TestService_TriggerSdkGeneration_AutoDetectBufGen(t *testing.T) {
	t.Run("auto-detects SDKs from buf.gen.yaml when managed by buf and no explicit preferences", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		sdkDir := t.TempDir()
		repoID := "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		// Create repo with proto file and buf.gen.yaml
		protoFile := filepath.Join(repoPath, "test.proto")
		require.NoError(t, os.WriteFile(protoFile, []byte("syntax = \"proto3\";"), 0o644))
		bufGenFile := filepath.Join(repoPath, "buf.gen.yaml")
		bufGenContent := `version: v2
plugins:
  - local: ["go", "run", "connectrpc.com/connect/cmd/protoc-gen-connect-go"]
    out: gen/go
  - local: ["go", "run", "google.golang.org/protobuf/cmd/protoc-gen-go"]
    out: gen/go
  - local: ["bunx", "@bufbuild/protoc-gen-es"]
    out: gen/js
`
		require.NoError(t, os.WriteFile(bufGenFile, []byte(bufGenContent), 0o644))
		// Skipped paths (hidden dirs, node_modules, vendor) must not contribute SDKs.
		skippedBufGen := filepath.Join(repoPath, ".agents", "skills", "protobuf", "buf.gen.yaml")
		require.NoError(t, os.MkdirAll(filepath.Dir(skippedBufGen), 0o750))
		require.NoError(t, os.WriteFile(skippedBufGen, []byte("version: v2\nplugins:\n  - remote: buf.build/protocolbuffers/java\n"), 0o644))

		cmds := [][]string{
			{"git", "init"},
			{"git", "config", "user.email", "test@test.com"},
			{"git", "config", "user.name", "Test"},
			{"git", "add", "."},
			{"git", "commit", "-m", "add proto and buf.gen.yaml"},
		}
		for _, args := range cmds {
			cmd := exec.Command(args[0], args[1:]...)
			cmd.Dir = repoPath
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "command %v failed: %s", args, string(out))
		}
		cmd := exec.Command("git", "rev-parse", "HEAD")
		cmd.Dir = repoPath
		out, err := cmd.Output()
		require.NoError(t, err)
		commitHash := strings.TrimSpace(string(out))

		runner := sdkgenerator.NewDefaultCommandRunner()
		svc := &service{
			repository:   mockRepo,
			sdkQueue:     mockQueue,
			rootPath:     tmpDir,
			sdkPath:      sdkDir,
			docGenerator: sdkgenerator.NewDocumentationGenerator(runner),
		}

		ctx := context.Background()
		orgID := "org-123"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				ManagedByBuf:   true,
				OrganizationId: orgID,
			}, nil)

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{}, nil)

		mockQueue.EXPECT().
			EnqueueSdkGenerationJobs(ctx, gomock.Len(3)).
			DoAndReturn(func(_ context.Context, jobs []*SdkGenerationJobDTO) error {
				sdks := make(map[SDK]bool)
				for _, j := range jobs {
					sdks[j.Sdk] = true
					assert.Equal(t, repoID, j.RepositoryId)
					assert.Equal(t, commitHash, j.CommitHash)
				}
				assert.True(t, sdks[SdkGoConnectRpc])
				assert.True(t, sdks[SdkGoProtobuf])
				assert.True(t, sdks[SdkJsBufbuildEs])
				return nil
			})

		err = svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		require.NoError(t, err)
	})

	t.Run("prefers configured SDK preferences over buf.gen.yaml on managed by buf repo", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		repoID := "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		commitHash := initGitRepoWithBufGen(t, repoPath, `version: v2
plugins:
  - remote: buf.build/protocolbuffers/go
    out: gen/go
  - remote: buf.build/bufbuild/es
    out: gen/js
`)

		svc := &service{
			repository: mockRepo,
			sdkQueue:   mockQueue,
			rootPath:   tmpDir,
		}

		ctx := context.Background()

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				ManagedByBuf:   true,
				OrganizationId: "org-123",
			}, nil)

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{
				{Id: "pref-1", RepositoryId: repoID, Sdk: SdkGoGrpc, Status: true},
				{Id: "pref-2", RepositoryId: repoID, Sdk: SdkGoProtobuf, Status: false},
				{Id: "pref-3", RepositoryId: repoID, Sdk: SdkJsBufbuildEs, Status: false},
			}, nil)

		mockQueue.EXPECT().
			EnqueueSdkGenerationJobs(ctx, gomock.Len(1)).
			DoAndReturn(func(_ context.Context, jobs []*SdkGenerationJobDTO) error {
				assert.Equal(t, SdkGoGrpc, jobs[0].Sdk)
				assert.Equal(t, repoID, jobs[0].RepositoryId)
				assert.Equal(t, commitHash, jobs[0].CommitHash)
				return nil
			})

		err := svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		require.NoError(t, err)
	})

	t.Run("does not fall back to buf.gen.yaml when all configured preferences are disabled", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		sdkDir := t.TempDir()
		repoID := "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		commitHash := initGitRepoWithBufGen(t, repoPath, `version: v2
plugins:
  - remote: buf.build/protocolbuffers/go
    out: gen/go
  - remote: buf.build/bufbuild/es
    out: gen/js
`)

		docGenerated := make(chan struct{}, 1)
		docRunner := sdkgenerator.NewMockCommandRunner()
		docRunner.RunFunc = func(_ context.Context, _ string, _ []string, _ string) ([]byte, error) {
			docFilePath := filepath.Join(sdkDir, "org-123", repoID, commitHash, "docs", "index.md")
			require.NoError(t, os.WriteFile(docFilePath, []byte("# Docs"), 0o644))
			select {
			case docGenerated <- struct{}{}:
			default:
			}
			return nil, nil
		}

		svc := &service{
			repository:   mockRepo,
			sdkQueue:     mockQueue,
			rootPath:     tmpDir,
			sdkPath:      sdkDir,
			docGenerator: sdkgenerator.NewDocumentationGenerator(docRunner),
		}

		ctx := context.Background()
		orgID := "org-123"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				ManagedByBuf:   true,
				OrganizationId: orgID,
			}, nil)

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{
				{Id: "pref-1", RepositoryId: repoID, Sdk: SdkGoProtobuf, Status: false},
				{Id: "pref-2", RepositoryId: repoID, Sdk: SdkJsBufbuildEs, Status: false},
			}, nil)

		// EnqueueSdkGenerationJobs must NOT be called even though buf.gen.yaml exists.
		err := svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		require.NoError(t, err)

		select {
		case <-docGenerated:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for async documentation generation")
		}
		docFilePath := filepath.Join(sdkDir, orgID, repoID, commitHash, "docs", "index.md")
		_, statErr := os.Stat(docFilePath)
		assert.NoError(t, statErr, "documentation index.md should still be generated")
	})

	t.Run("does not auto-detect from buf.gen.yaml when repository is not managed by buf", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		sdkDir := t.TempDir()
		repoID := "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		commitHash := initGitRepoWithBufGen(t, repoPath, `version: v2
plugins:
  - remote: buf.build/protocolbuffers/go
    out: gen/go
`)

		docGenerated := make(chan struct{}, 1)
		docRunner := sdkgenerator.NewMockCommandRunner()
		docRunner.RunFunc = func(_ context.Context, _ string, _ []string, _ string) ([]byte, error) {
			select {
			case docGenerated <- struct{}{}:
			default:
			}
			return nil, nil
		}

		svc := &service{
			repository:   mockRepo,
			sdkQueue:     mockQueue,
			rootPath:     tmpDir,
			sdkPath:      sdkDir,
			docGenerator: sdkgenerator.NewDocumentationGenerator(docRunner),
		}

		ctx := context.Background()
		orgID := "org-123"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				ManagedByBuf:   false,
				OrganizationId: orgID,
			}, nil)

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{}, nil)

		// EnqueueSdkGenerationJobs must NOT be called for non-Buf repos.
		err := svc.TriggerSdkGeneration(ctx, repoID, commitHash)
		require.NoError(t, err)

		select {
		case <-docGenerated:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for async documentation generation")
		}
	})
}

func initGitRepoWithBufGen(t *testing.T, repoPath, bufGenContent string) string {
	t.Helper()

	require.NoError(t, os.WriteFile(filepath.Join(repoPath, "test.proto"), []byte("syntax = \"proto3\";\npackage test.v1;\nmessage Ping {}\n"), 0o644))
	if bufGenContent != "" {
		require.NoError(t, os.WriteFile(filepath.Join(repoPath, "buf.gen.yaml"), []byte(bufGenContent), 0o644))
	}

	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@test.com"},
		{"git", "config", "user.name", "Test"},
		{"git", "add", "."},
		{"git", "commit", "-m", "initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "command %v failed: %s", args, string(out))
	}

	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = repoPath
	out, err := cmd.Output()
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
}

func TestDetectSdksFromBufGen(t *testing.T) {
	yamlContent := `version: v2
plugins:
  - local: ["go", "run", "connectrpc.com/connect/cmd/protoc-gen-connect-go"]
  - local: ["go", "run", "google.golang.org/protobuf/cmd/protoc-gen-go"]
  - local: ["go", "run", "google.golang.org/grpc/cmd/protoc-gen-go-grpc"]
  - local: ["bunx", "@connectrpc/protoc-gen-connect-query"]
  - local: ["bunx", "@bufbuild/protoc-gen-es"]
  - local: ["protoc-gen-prost"]
  - local: ["protoc-gen-tonic"]
  - remote: buf.build/protocolbuffers/java
  - remote: buf.build/grpc/java
  - remote: buf.build/protocolbuffers/csharp
  - remote: buf.build/grpc/csharp
  - remote: buf.build/protocolbuffers/js
`
	sdks := detectSdksFromBufGen([]byte(yamlContent))
	assert.Contains(t, sdks, SdkGoConnectRpc)
	assert.Contains(t, sdks, SdkGoProtobuf)
	assert.Contains(t, sdks, SdkGoGrpc)
	assert.Contains(t, sdks, SdkJsConnectrpc)
	assert.Contains(t, sdks, SdkJsBufbuildEs)
	assert.Contains(t, sdks, SdkRustProtobuf)
	assert.Contains(t, sdks, SdkRustGrpc)
	assert.Contains(t, sdks, SdkJavaProtobuf)
	assert.Contains(t, sdks, SdkJavaGrpc)
	assert.Contains(t, sdks, SdkCsharpProtobuf)
	assert.Contains(t, sdks, SdkCsharpGrpc)
	assert.Contains(t, sdks, SdkJsProtobuf)
}

func TestService_GenerateSDK(t *testing.T) {
	t.Run("error - repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkPath:    "./sdk",
		}

		ctx := context.Background()
		repoID := "repo-123"
		commitHash := "abc123"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(nil, errors.New("repository not found"))

		err := svc.GenerateSDK(ctx, repoID, commitHash, SdkGoProtobuf)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to fetch repository")
	})

	t.Run("error - no proto files found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		tmpDir := t.TempDir()
		sdkDir := t.TempDir()

		repoID := uuid.NewString()
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		// Initialize git repo with empty commit
		commitHash := initGitRepoWithEmptyCommit(t, repoPath)

		svc := &service{
			rootPath:    tmpDir,
			repository:  mockRepo,
			sdkPath:     sdkDir,
			sdkRegistry: sdkgenerator.NewRegistry(nil),
		}

		ctx := context.Background()
		orgID := "org-123"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		err := svc.GenerateSDK(ctx, repoID, commitHash, SdkGoProtobuf)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no proto files found")
	})

	t.Run("error - unsupported SDK type", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		tmpDir := t.TempDir()
		sdkDir := t.TempDir()

		repoID := uuid.NewString()
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		commitHash := initGitRepoWithProtoFile(t, repoPath)

		cfg := &config.Config{
			SdkGeneration: config.SdkGenerationConfig{
				OutputPath: sdkDir,
			},
		}

		svc := NewService(mockRepo, nil, nil, cfg).(*service)
		svc.rootPath = tmpDir

		ctx := context.Background()
		orgID := "org-123"

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		err := svc.GenerateSDK(ctx, repoID, commitHash, SDK("INVALID_SDK"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported SDK type")
	})
}

func TestService_FindProtoFiles(t *testing.T) {
	t.Run("finds proto files in nested directories", func(t *testing.T) {
		tmpDir := t.TempDir()

		require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "proto", "v1"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "proto", "user.proto"), []byte("syntax = \"proto3\";"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "proto", "v1", "api.proto"), []byte("syntax = \"proto3\";"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README.md"), []byte("# Test"), 0o644))

		protoFiles, err := sdkgenerator.FindProtoFiles(tmpDir)
		require.NoError(t, err)
		assert.Len(t, protoFiles, 2)

		assert.Contains(t, protoFiles, filepath.Join("proto", "user.proto"))
		assert.Contains(t, protoFiles, filepath.Join("proto", "v1", "api.proto"))
	})

	t.Run("returns empty when no proto files", func(t *testing.T) {
		tmpDir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README.md"), []byte("# Test"), 0o644))

		protoFiles, err := sdkgenerator.FindProtoFiles(tmpDir)
		require.NoError(t, err)
		assert.Len(t, protoFiles, 0)
	})

	t.Run("error on invalid directory", func(t *testing.T) {
		_, err := sdkgenerator.FindProtoFiles("/nonexistent/directory")
		require.Error(t, err)
	})
}

func TestService_GetSdkDirName(t *testing.T) {
	tests := []struct {
		sdk      SDK
		expected string
	}{
		{SdkGoProtobuf, "go-protobuf"},
		{SdkGoConnectRpc, "go-connectrpc"},
		{SdkGoGrpc, "go-grpc"},
		{SdkJsBufbuildEs, "js-bufbuild-es"},
		{SdkJsProtobuf, "js-protobuf"},
		{SdkJsConnectrpc, "js-connectrpc"},
		{SDK("UNKNOWN"), "unknown"},
	}

	for _, tt := range tests {
		t.Run(string(tt.sdk), func(t *testing.T) {
			result := sdkgenerator.SDK(tt.sdk).DirName()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestService_GenerateDocumentation(t *testing.T) {
	t.Run("error - no proto files found", func(t *testing.T) {
		tmpDir := t.TempDir()
		sdkDir := t.TempDir()

		svc := &service{
			sdkPath: sdkDir,
		}

		ctx := context.Background()
		repoID := "repo-123"
		commitHash := "abc123"
		orgID := "org-123"

		err := svc.GenerateDocumentation(ctx, &RepositoryDTO{Id: repoID, OrganizationId: orgID}, commitHash, tmpDir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no proto files found")
	})

	t.Run("error - invalid directory", func(t *testing.T) {
		sdkDir := t.TempDir()

		svc := &service{
			sdkPath: sdkDir,
		}

		ctx := context.Background()
		repoID := "repo-123"
		commitHash := "abc123"
		orgID := "org-123"

		err := svc.GenerateDocumentation(ctx, &RepositoryDTO{Id: repoID, OrganizationId: orgID}, commitHash, "/nonexistent/path")
		require.Error(t, err)
	})

	t.Run("skips generation when index.md already exists for commit", func(t *testing.T) {
		sdkDir := t.TempDir()
		repoID := "repo-123"
		commitHash := "abc123"
		orgID := "org-123"

		docsDir := filepath.Join(sdkDir, orgID, repoID, commitHash, "docs")
		require.NoError(t, os.MkdirAll(docsDir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(docsDir, "index.md"), []byte("# Docs\n"), 0o600))

		mockRunner := sdkgenerator.NewMockCommandRunner()
		svc := &service{
			sdkPath:      sdkDir,
			docGenerator: sdkgenerator.NewDocumentationGenerator(mockRunner),
		}

		err := svc.GenerateDocumentation(context.Background(), &RepositoryDTO{Id: repoID, OrganizationId: orgID}, commitHash, "/nonexistent/path")
		require.NoError(t, err)
		assert.Empty(t, mockRunner.Calls)
	})
}

func TestNewService_WithConfig(t *testing.T) {
	t.Run("uses default SDK path when config is nil", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)

		svc := NewService(mockRepo, nil, nil, nil)
		concrete, ok := svc.(*service)
		require.True(t, ok)
		assert.Equal(t, "./sdk", concrete.sdkPath)
	})

	t.Run("uses custom SDK path from config", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)

		cfg := &config.Config{
			SdkGeneration: config.SdkGenerationConfig{
				OutputPath: "/custom/sdk/path",
			},
		}

		svc := NewService(mockRepo, nil, nil, cfg)
		concrete, ok := svc.(*service)
		require.True(t, ok)
		assert.Equal(t, "/custom/sdk/path", concrete.sdkPath)
	})

	t.Run("initializes SDK registry", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)

		cfg := &config.Config{
			SdkGeneration: config.SdkGenerationConfig{
				OutputPath: "./sdk",
			},
		}

		svc := NewService(mockRepo, nil, nil, cfg)
		concrete, ok := svc.(*service)
		require.True(t, ok)

		require.NotNil(t, concrete.sdkRegistry)

		generators := concrete.sdkRegistry.List()
		assert.Len(t, generators, 12)

		_, err := concrete.sdkRegistry.Get(sdkgenerator.SdkGoProtobuf)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkGoConnectRpc)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkGoGrpc)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkJsBufbuildEs)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkJsProtobuf)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkJsConnectrpc)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkRustProtobuf)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkRustGrpc)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkJavaProtobuf)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkJavaGrpc)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkCsharpProtobuf)
		assert.NoError(t, err)
		_, err = concrete.sdkRegistry.Get(sdkgenerator.SdkCsharpGrpc)
		assert.NoError(t, err)
	})

	t.Run("SDK DirName returns correct values", func(t *testing.T) {
		assert.Equal(t, "go-protobuf", sdkgenerator.SdkGoProtobuf.DirName())
		assert.Equal(t, "go-connectrpc", sdkgenerator.SdkGoConnectRpc.DirName())
		assert.Equal(t, "go-grpc", sdkgenerator.SdkGoGrpc.DirName())
		assert.Equal(t, "js-bufbuild-es", sdkgenerator.SdkJsBufbuildEs.DirName())
		assert.Equal(t, "js-protobuf", sdkgenerator.SdkJsProtobuf.DirName())
		assert.Equal(t, "js-connectrpc", sdkgenerator.SdkJsConnectrpc.DirName())
	})
}

func TestService_UpdateSdkPreferences(t *testing.T) {
	t.Run("success - updates preferences and enqueues trigger job", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
			sdkQueue:   mockQueue,
		}

		const repoID = "repo-123"
		const orgID = "org-123"
		const userID = "user-123"
		const repoPath = "./repos/repo-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			UpdateSdkPreferences(ctx, repoID, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ string, prefs []SdkPreferencesDTO) error {
				assert.Len(t, prefs, 2)
				return nil
			})

		mockQueue.EXPECT().
			EnqueueSdkTriggerJob(ctx, gomock.Any()).
			DoAndReturn(func(_ context.Context, job *SdkTriggerJobDTO) error {
				assert.Equal(t, repoID, job.RepositoryId)
				assert.Equal(t, repoPath, job.RepoPath)
				assert.Equal(t, SdkGenerationJobStatusPending, job.Status)
				return nil
			})

		err := svc.UpdateSdkPreferences(ctx, &registryv1.UpdateSdkPreferencesRequest{
			Id: repoID,
			SdkPreferences: []*registryv1.SdkPreference{
				{Sdk: registryv1.SDK_SDK_GO_PROTOBUF, Status: true},
				{Sdk: registryv1.SDK_SDK_GO_CONNECTRPC, Status: true},
			},
		})
		require.NoError(t, err)
	})

	t.Run("success - no trigger job when queue is nil", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
			sdkQueue:   nil,
		}

		const repoID = "repo-123"
		const orgID = "org-123"
		const userID = "user-123"
		const repoPath = "./repos/repo-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
				Path:           repoPath,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			UpdateSdkPreferences(ctx, repoID, gomock.Any()).
			Return(nil)

		err := svc.UpdateSdkPreferences(ctx, &registryv1.UpdateSdkPreferencesRequest{
			Id: repoID,
			SdkPreferences: []*registryv1.SdkPreference{
				{Sdk: registryv1.SDK_SDK_GO_PROTOBUF, Status: true},
			},
		})
		require.NoError(t, err)
	})

	t.Run("error - repository not found", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoID = "repo-123"
		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(nil, ErrRepositoryNotFound)

		err := svc.UpdateSdkPreferences(ctx, &registryv1.UpdateSdkPreferencesRequest{
			Id: repoID,
			SdkPreferences: []*registryv1.SdkPreference{
				{Sdk: registryv1.SDK_SDK_GO_PROTOBUF, Status: true},
			},
		})
		require.Error(t, err)
		assert.ErrorContains(t, err, "repository not found")
	})

	t.Run("error - user not owner", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
		}

		const repoID = "repo-123"
		const orgID = "org-123"
		const userID = "user-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "test-repo",
				OrganizationId: orgID,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleReader, nil)

		err := svc.UpdateSdkPreferences(ctx, &registryv1.UpdateSdkPreferencesRequest{
			Id: repoID,
			SdkPreferences: []*registryv1.SdkPreference{
				{Sdk: registryv1.SDK_SDK_GO_PROTOBUF, Status: true},
			},
		})
		require.Error(t, err)
		assert.ErrorContains(t, err, "only organization owners can perform this operation")
	})

	t.Run("success - managed by buf repo updates preferences and enqueues trigger job", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
			sdkQueue:   mockQueue,
		}

		const repoID = "repo-123"
		const orgID = "org-123"
		const userID = "user-123"
		const repoPath = "./repos/repo-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "buf-repo",
				OrganizationId: orgID,
				Path:           repoPath,
				ManagedByBuf:   true,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			UpdateSdkPreferences(ctx, repoID, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ string, prefs []SdkPreferencesDTO) error {
				require.Len(t, prefs, 2)
				assert.Equal(t, SdkGoGrpc, prefs[0].Sdk)
				assert.True(t, prefs[0].Status)
				assert.Equal(t, SdkGoProtobuf, prefs[1].Sdk)
				assert.False(t, prefs[1].Status)
				return nil
			})

		mockQueue.EXPECT().
			EnqueueSdkTriggerJob(ctx, gomock.Any()).
			Return(nil)

		err := svc.UpdateSdkPreferences(ctx, &registryv1.UpdateSdkPreferencesRequest{
			Id: repoID,
			SdkPreferences: []*registryv1.SdkPreference{
				{Sdk: registryv1.SDK_SDK_GO_GRPC, Status: true},
				{Sdk: registryv1.SDK_SDK_GO_PROTOBUF, Status: false},
			},
		})
		require.NoError(t, err)
	})

	t.Run("success - managed by buf repo saves all disabled preferences without enqueueing trigger job", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockOrgRepo := authorization.NewMockMemberRoleChecker(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   t.TempDir(),
			repository: mockRepo,
			orgRepo:    mockOrgRepo,
			sdkQueue:   mockQueue,
		}

		const repoID = "repo-123"
		const orgID = "org-123"
		const userID = "user-123"
		const repoPath = "./repos/repo-123"
		ctx := testAuthInterceptor(userID)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:             repoID,
				Name:           "buf-repo",
				OrganizationId: orgID,
				Path:           repoPath,
				ManagedByBuf:   true,
			}, nil)

		mockOrgRepo.EXPECT().
			GetMemberRole(ctx, orgID, userID).
			Return(authorization.MemberRoleOwner, nil)

		mockRepo.EXPECT().
			UpdateSdkPreferences(ctx, repoID, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ string, prefs []SdkPreferencesDTO) error {
				require.Len(t, prefs, 2)
				assert.False(t, prefs[0].Status)
				assert.False(t, prefs[1].Status)
				return nil
			})

		// EnqueueSdkTriggerJob must NOT be called when all preferences are disabled.
		err := svc.UpdateSdkPreferences(ctx, &registryv1.UpdateSdkPreferencesRequest{
			Id: repoID,
			SdkPreferences: []*registryv1.SdkPreference{
				{Sdk: registryv1.SDK_SDK_GO_PROTOBUF, Status: false},
				{Sdk: registryv1.SDK_SDK_JS_BUFBUILD_ES, Status: false},
			},
		})
		require.NoError(t, err)
	})
}

func TestService_ProcessSdkTrigger(t *testing.T) {
	t.Run("success - creates SDK generation jobs for all commits", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		const repoID = "repo-123"
		const repoPath = "./repos/repo-123"

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{
				{Id: "pref-1", RepositoryId: repoID, Sdk: SdkGoProtobuf, Status: true},
				{Id: "pref-2", RepositoryId: repoID, Sdk: SdkGoConnectRpc, Status: true},
			}, nil)

		mockRepo.EXPECT().
			GetCommits(ctx, repoPath, 1, 10000).
			Return([]*registryv1.Commit{
				{Id: "commit-1", Message: "First commit"},
				{Id: "commit-2", Message: "Second commit"},
			}, 2, nil)

		mockQueue.EXPECT().
			EnqueueSdkGenerationJobs(ctx, gomock.Any()).
			DoAndReturn(func(_ context.Context, jobs []*SdkGenerationJobDTO) error {
				require.Len(t, jobs, 4)
				return nil
			})

		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.NoError(t, err)
	})

	t.Run("success - no jobs when no commits exist", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		const repoID = "repo-123"
		const repoPath = "./repos/repo-123"

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{
				{Id: "pref-1", RepositoryId: repoID, Sdk: SdkGoProtobuf, Status: true},
			}, nil)

		mockRepo.EXPECT().
			GetCommits(ctx, repoPath, 1, 10000).
			Return([]*registryv1.Commit{}, 0, nil)

		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.NoError(t, err)
	})

	t.Run("success - no jobs when repository is explicitly empty", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		const repoID = "repo-123"
		const repoPath = "./repos/repo-123"

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{
				{Id: "pref-1", RepositoryId: repoID, Sdk: SdkGoProtobuf, Status: true},
			}, nil)

		mockRepo.EXPECT().
			GetCommits(ctx, repoPath, 1, 10000).
			Return(nil, 0, connect.NewError(connect.CodeNotFound, fmt.Errorf("failed to get repository HEAD: %w", ErrEmptyRepository)))

		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.NoError(t, err)
	})

	t.Run("error - returns unexpected git read failure to worker", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		const repoID = "repo-123"
		const repoPath = "./repos/repo-123"

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{
				{Id: "pref-1", RepositoryId: repoID, Sdk: SdkGoProtobuf, Status: true},
			}, nil)

		readErr := connect.NewError(connect.CodeNotFound, errors.New("failed to open git repository"))
		mockRepo.EXPECT().
			GetCommits(ctx, repoPath, 1, 10000).
			Return(nil, 0, readErr)

		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.Error(t, err)
		assert.ErrorIs(t, err, readErr)
	})

	t.Run("success - no jobs when all preferences disabled", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		const repoID = "repo-123"
		const repoPath = "./repos/repo-123"

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{
				{Id: "pref-1", RepositoryId: repoID, Sdk: SdkGoProtobuf, Status: false},
			}, nil)

		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.NoError(t, err)
	})

	t.Run("error - failed to get SDK preferences", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		const repoID = "repo-123"
		const repoPath = "./repos/repo-123"

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return(nil, errors.New("database error"))

		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.Error(t, err)
	})

	t.Run("success - queue not configured", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkQueue:   nil,
		}

		err := svc.ProcessSdkTrigger(context.Background(), "repo-123", "./repos/repo-123")
		require.NoError(t, err)
	})

	t.Run("success - auto-detects per commit from buf.gen.yaml when managed by buf and preferences unconfigured", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		const repoID = "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		commit1 := initGitRepoWithBufGen(t, repoPath, `version: v2
plugins:
  - remote: buf.build/protocolbuffers/go
    out: gen/go
`)

		require.NoError(t, os.WriteFile(filepath.Join(repoPath, "buf.gen.yaml"), []byte(`version: v2
plugins:
  - remote: buf.build/protocolbuffers/go
    out: gen/go
  - remote: buf.build/bufbuild/es
    out: gen/js
`), 0o644))
		for _, args := range [][]string{{"git", "add", "."}, {"git", "commit", "-m", "add js sdk"}} {
			cmd := exec.Command(args[0], args[1:]...)
			cmd.Dir = repoPath
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "command %v failed: %s", args, string(out))
		}
		cmd := exec.Command("git", "rev-parse", "HEAD")
		cmd.Dir = repoPath
		out, err := cmd.Output()
		require.NoError(t, err)
		commit2 := strings.TrimSpace(string(out))

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{}, nil)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:           repoID,
				Path:         repoPath,
				ManagedByBuf: true,
			}, nil)

		mockRepo.EXPECT().
			GetCommits(ctx, repoPath, 1, 10000).
			Return([]*registryv1.Commit{
				{Id: commit2, Message: "add js sdk"},
				{Id: commit1, Message: "initial commit"},
			}, 2, nil)

		mockQueue.EXPECT().
			EnqueueSdkGenerationJobs(ctx, gomock.Len(3)).
			DoAndReturn(func(_ context.Context, jobs []*SdkGenerationJobDTO) error {
				byCommit := make(map[string][]SDK)
				for _, j := range jobs {
					assert.Equal(t, repoID, j.RepositoryId)
					byCommit[j.CommitHash] = append(byCommit[j.CommitHash], j.Sdk)
				}
				assert.ElementsMatch(t, []SDK{SdkGoProtobuf}, byCommit[commit1])
				assert.ElementsMatch(t, []SDK{SdkGoProtobuf, SdkJsBufbuildEs}, byCommit[commit2])
				return nil
			})

		err = svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.NoError(t, err)
	})

	t.Run("success - no jobs when managed by buf, unconfigured, and no buf.gen.yaml", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		const repoID = "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		commitHash := initGitRepoWithBufGen(t, repoPath, "")

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{}, nil)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:           repoID,
				Path:         repoPath,
				ManagedByBuf: true,
			}, nil)

		mockRepo.EXPECT().
			GetCommits(ctx, repoPath, 1, 10000).
			Return([]*registryv1.Commit{{Id: commitHash, Message: "initial commit"}}, 1, nil)

		// EnqueueSdkGenerationJobs must NOT be called when no SDKs are detected.
		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.NoError(t, err)
	})

	t.Run("success - prefers configured preferences over buf.gen.yaml on managed by buf repo", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		const repoID = "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		commitHash := initGitRepoWithBufGen(t, repoPath, `version: v2
plugins:
  - remote: buf.build/protocolbuffers/go
    out: gen/go
  - remote: buf.build/bufbuild/es
    out: gen/js
`)

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{
				{Id: "pref-1", RepositoryId: repoID, Sdk: SdkGoGrpc, Status: true},
				{Id: "pref-2", RepositoryId: repoID, Sdk: SdkGoProtobuf, Status: false},
			}, nil)

		mockRepo.EXPECT().
			GetCommits(ctx, repoPath, 1, 10000).
			Return([]*registryv1.Commit{{Id: commitHash, Message: "initial commit"}}, 1, nil)

		mockQueue.EXPECT().
			EnqueueSdkGenerationJobs(ctx, gomock.Len(1)).
			DoAndReturn(func(_ context.Context, jobs []*SdkGenerationJobDTO) error {
				assert.Equal(t, SdkGoGrpc, jobs[0].Sdk)
				assert.Equal(t, commitHash, jobs[0].CommitHash)
				return nil
			})

		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.NoError(t, err)
	})

	t.Run("success - does not fall back to buf.gen.yaml when all preferences disabled on managed by buf repo", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		tmpDir := t.TempDir()
		const repoID = "repo-123"
		repoPath := filepath.Join(tmpDir, repoID)
		require.NoError(t, os.MkdirAll(repoPath, 0o750))

		_ = initGitRepoWithBufGen(t, repoPath, `version: v2
plugins:
  - remote: buf.build/protocolbuffers/go
    out: gen/go
`)

		svc := &service{
			rootPath:   tmpDir,
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{
				{Id: "pref-1", RepositoryId: repoID, Sdk: SdkGoProtobuf, Status: false},
				{Id: "pref-2", RepositoryId: repoID, Sdk: SdkJsBufbuildEs, Status: false},
			}, nil)

		// Neither GetCommits nor EnqueueSdkGenerationJobs should be called.
		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.NoError(t, err)
	})

	t.Run("success - no jobs when unconfigured on non-buf repo", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		const repoID = "repo-123"
		const repoPath = "./repos/repo-123"

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{}, nil)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(&RepositoryDTO{
				Id:           repoID,
				Path:         repoPath,
				ManagedByBuf: false,
			}, nil)

		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.NoError(t, err)
	})

	t.Run("error - failed to fetch repository when preferences unconfigured", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		mockRepo := NewMockRepository(ctrl)
		mockQueue := NewMockSdkGenerationQueue(ctrl)

		svc := &service{
			rootPath:   "./repos",
			repository: mockRepo,
			sdkQueue:   mockQueue,
		}

		ctx := context.Background()
		const repoID = "repo-123"
		const repoPath = "./repos/repo-123"

		mockRepo.EXPECT().
			GetSdkPreferences(ctx, repoID).
			Return([]SdkPreferencesDTO{}, nil)

		mockRepo.EXPECT().
			GetRepositoryById(ctx, repoID).
			Return(nil, errors.New("repository database error"))

		err := svc.ProcessSdkTrigger(ctx, repoID, repoPath)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "repository database error")
	})
}

func TestSdkGenerationJobDTO(t *testing.T) {
	t.Run("creates valid DTO", func(t *testing.T) {
		now := time.Now().UTC()
		dto := &SdkGenerationJobDTO{
			Id:           uuid.NewString(),
			RepositoryId: uuid.NewString(),
			CommitHash:   "abc123def456",
			Sdk:          SdkGoProtobuf,
			Status:       SdkGenerationJobStatusPending,
			Attempts:     0,
			MaxAttempts:  5,
			CreatedAt:    now,
		}

		assert.NotEmpty(t, dto.Id)
		assert.NotEmpty(t, dto.RepositoryId)
		assert.Equal(t, "abc123def456", dto.CommitHash)
		assert.Equal(t, SdkGoProtobuf, dto.Sdk)
		assert.Equal(t, SdkGenerationJobStatusPending, dto.Status)
		assert.Equal(t, 0, dto.Attempts)
		assert.Equal(t, 5, dto.MaxAttempts)
		assert.Equal(t, now, dto.CreatedAt)
	})
}

type mockStreamCommandRunner struct {
	*sdkgenerator.MockCommandRunner
	StreamFunc func(ctx context.Context, name string, args []string, workDir string, stdin io.Reader, stdout, stderr io.Writer) error
}

func (m *mockStreamCommandRunner) Stream(ctx context.Context, name string, args []string, workDir string, stdin io.Reader, stdout, stderr io.Writer) error {
	m.Calls = append(m.Calls, sdkgenerator.MockRunCall{
		Name:    name,
		Args:    args,
		WorkDir: workDir,
	})
	if m.StreamFunc != nil {
		return m.StreamFunc(ctx, name, args, workDir, stdin, stdout, stderr)
	}
	return nil
}

func TestService_installJsDependencies(t *testing.T) {
	t.Run("installs missing packages when depcheck exits non-zero with valid JSON", func(t *testing.T) {
		mockRunner := sdkgenerator.NewMockCommandRunner()
		mockRunner.RunCombinedFunc = func(_ context.Context, name string, _ []string, _ string) ([]byte, error) {
			if name == "npx" {
				return []byte(`{"missing":{"@bufbuild/protobuf":["index.ts"]}}`), errors.New("exit status 255")
			}
			return []byte("added 1 package"), nil
		}

		sdkDir := t.TempDir()

		svc := &service{runner: mockRunner}
		require.NoError(t, svc.installJsDependencies(context.Background(), sdkDir))

		_, statErr := os.Stat(filepath.Join(sdkDir, "package.json"))
		require.NoError(t, statErr)

		require.Len(t, mockRunner.Calls, 2)
		assert.Equal(t, "npx", mockRunner.Calls[0].Name)
		assert.Equal(t, []string{"--yes", "depcheck", "--json"}, mockRunner.Calls[0].Args)
		assert.Equal(t, "npm", mockRunner.Calls[1].Name)
		assert.Equal(t, []string{"install", "--save", "@bufbuild/protobuf"}, mockRunner.Calls[1].Args)
	})

	t.Run("ignores npm warn/notice stderr when using StreamRunner", func(t *testing.T) {
		mockRunner := &mockStreamCommandRunner{
			MockCommandRunner: sdkgenerator.NewMockCommandRunner(),
			StreamFunc: func(_ context.Context, _ string, _ []string, _ string, _ io.Reader, stdout, stderr io.Writer) error {
				_, _ = stderr.Write([]byte("npm warn exec The following package was not found and will be installed: depcheck@1.4.7\nnpm notice New major version of npm available!\n"))
				_, _ = stdout.Write([]byte(`{"dependencies":[],"devDependencies":[],"missing":{"@bufbuild/protobuf":["user/v1/user_pb.ts"]},"using":{},"invalidFiles":{},"invalidDirs":{}}` + "\n"))
				return errors.New("exit status 255")
			},
		}
		mockRunner.RunCombinedFunc = func(_ context.Context, _ string, _ []string, _ string) ([]byte, error) {
			return []byte("added 1 package"), nil
		}

		sdkDir := t.TempDir()

		svc := &service{runner: mockRunner}
		require.NoError(t, svc.installJsDependencies(context.Background(), sdkDir))

		require.Len(t, mockRunner.Calls, 2)
		assert.Equal(t, "npx", mockRunner.Calls[0].Name)
		assert.Equal(t, []string{"--yes", "depcheck", "--json"}, mockRunner.Calls[0].Args)
		assert.Equal(t, "npm", mockRunner.Calls[1].Name)
		assert.Equal(t, []string{"install", "--save", "@bufbuild/protobuf"}, mockRunner.Calls[1].Args)
	})

	t.Run("parses depcheck JSON when combined output includes npm warn prefix", func(t *testing.T) {
		mockRunner := sdkgenerator.NewMockCommandRunner()
		mockRunner.RunCombinedFunc = func(_ context.Context, name string, _ []string, _ string) ([]byte, error) {
			if name == "npx" {
				return []byte("npm warn exec The following package was not found and will be installed: depcheck@1.4.7\n" +
					`{"dependencies":[],"devDependencies":[],"missing":{"@bufbuild/protobuf":["user/v1/user_pb.ts"]}}` + "\n"), errors.New("exit status 255")
			}
			return []byte("added 1 package"), nil
		}

		sdkDir := t.TempDir()

		svc := &service{runner: mockRunner}
		require.NoError(t, svc.installJsDependencies(context.Background(), sdkDir))

		require.Len(t, mockRunner.Calls, 2)
		assert.Equal(t, "npm", mockRunner.Calls[1].Name)
		assert.Equal(t, []string{"install", "--save", "@bufbuild/protobuf"}, mockRunner.Calls[1].Args)
	})

	t.Run("returns error when depcheck fails with non-JSON output", func(t *testing.T) {
		mockRunner := sdkgenerator.NewMockCommandRunner()
		mockRunner.RunCombinedFunc = func(_ context.Context, _ string, _ []string, _ string) ([]byte, error) {
			return []byte("npm ERR! network unreachable"), errors.New("exit status 1")
		}

		sdkDir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(sdkDir, "package.json"), []byte("{}"), 0o600))

		svc := &service{runner: mockRunner}
		err := svc.installJsDependencies(context.Background(), sdkDir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "depcheck failed")
	})

	t.Run("returns error with stderr details when StreamRunner fails without JSON", func(t *testing.T) {
		mockRunner := &mockStreamCommandRunner{
			MockCommandRunner: sdkgenerator.NewMockCommandRunner(),
			StreamFunc: func(_ context.Context, _ string, _ []string, _ string, _ io.Reader, _, stderr io.Writer) error {
				_, _ = stderr.Write([]byte("npm ERR! network unreachable\n"))
				return errors.New("exit status 1")
			},
		}

		sdkDir := t.TempDir()

		svc := &service{runner: mockRunner}
		err := svc.installJsDependencies(context.Background(), sdkDir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "depcheck failed")
		assert.Contains(t, err.Error(), "npm ERR! network unreachable")
	})
}

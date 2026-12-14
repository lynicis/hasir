package registry

import (
	"context"

	registryv1 "hasir/proto/gen/go/registry/v1"
)

type Repository interface {
	ListCachedPackages(ctx context.Context, repositoryId string) ([]CachedPackageDTO, error)
	UpsertCachedPackage(ctx context.Context, record CachedPackageDTO) (*CachedPackageDTO, error)
	GetCachedPackageById(ctx context.Context, repositoryId, packageId string) (*CachedPackageDTO, error)
	DeleteCachedPackage(ctx context.Context, repositoryId, packageId string) error
	FindOrgSeedPackage(ctx context.Context, organizationId, repositoryId, name, ref string) (*CachedPackageDTO, error)
	CreateRepository(ctx context.Context, repo *RepositoryDTO) error
	GetRepositoryByName(ctx context.Context, name string) (*RepositoryDTO, error)
	GetRepositoryById(ctx context.Context, id string) (*RepositoryDTO, error)
	GetRepositoryBySlug(ctx context.Context, organizationSlug, repositorySlug string) (*RepositoryDTO, error)
	GetRepositories(ctx context.Context, page, pageSize int) (*[]RepositoryDTO, error)
	GetRepositoriesByOrganizationId(ctx context.Context, organizationId string) (*[]RepositoryDTO, error)
	GetRepositoriesByUser(ctx context.Context, userId string, page, pageSize int) (*[]RepositoryDTO, error)
	GetRepositoriesByUserCount(ctx context.Context, userId string) (int, error)
	GetRepositoriesByUserAndOrganization(ctx context.Context, userId, organizationId string, page, pageSize int) (*[]RepositoryDTO, error)
	GetRepositoriesByUserAndOrganizationCount(ctx context.Context, userId, organizationId string) (int, error)
	UpdateRepository(ctx context.Context, repo *RepositoryDTO) error
	DeleteRepository(ctx context.Context, id string) error
	DeleteRepositoriesByOrganizationId(ctx context.Context, organizationId string) error
	UpdateSdkPreferences(ctx context.Context, repositoryId string, preferences []SdkPreferencesDTO) error
	GetSdkPreferences(ctx context.Context, repositoryId string) ([]SdkPreferencesDTO, error)
	GetSdkPreferencesByRepositoryIds(ctx context.Context, repositoryIds []string) (map[string][]SdkPreferencesDTO, error)
	GetCommits(ctx context.Context, repoPath string, page, pageSize int) ([]*registryv1.Commit, int, error)
	GetRecentCommit(ctx context.Context, repoPath string) (*registryv1.Commit, error)
	GetFileTree(ctx context.Context, repoPath string, subPath *string) (*registryv1.GetFileTreeResponse, error)
	GetFilePreview(ctx context.Context, repoPath, filePath string) (*registryv1.GetFilePreviewResponse, error)
}

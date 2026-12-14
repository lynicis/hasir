package registry

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/timestamppb"

	"hasir/api/pkg/authentication"
	"hasir/api/pkg/authorization"
	registryv1 "hasir/proto/gen/go/registry/v1"
)

var packageSources = map[string]registryv1.CachedPackageSource{
	"manual": registryv1.CachedPackageSource_CACHED_PACKAGE_SOURCE_MANUAL,
	"auto":   registryv1.CachedPackageSource_CACHED_PACKAGE_SOURCE_AUTO,
	"seeded": registryv1.CachedPackageSource_CACHED_PACKAGE_SOURCE_SEEDED,
}

var packageStatuses = map[string]registryv1.CachedPackageStatus{
	"cached":  registryv1.CachedPackageStatus_CACHED_PACKAGE_STATUS_CACHED,
	"syncing": registryv1.CachedPackageStatus_CACHED_PACKAGE_STATUS_SYNCING,
	"failed":  registryv1.CachedPackageStatus_CACHED_PACKAGE_STATUS_FAILED,
}

func cachedPackageProto(row CachedPackageDTO) *registryv1.CachedPackage {
	pkg := &registryv1.CachedPackage{
		Id: row.Id, RepositoryId: row.RepositoryId, ModuleName: row.ModuleName, Ref: row.Ref,
		Commit: row.Commit, Digest: row.Digest, ErrorMessage: row.ErrorMessage,
		Source: packageSources[row.Source], Status: packageStatuses[row.Status],
	}
	if row.LastSyncedAt != nil {
		pkg.LastSyncedAt = timestamppb.New(*row.LastSyncedAt)
	}
	for _, dep := range row.TransitiveDeps {
		pkg.TransitiveDeps = append(pkg.TransitiveDeps, &registryv1.CachedPackageDependency{
			Name: dep.ModuleName, Commit: dep.Commit, Digest: dep.Digest,
		})
	}
	return pkg
}

func (s *service) GetRepositoryCachedPackages(ctx context.Context, req *registryv1.GetRepositoryCachedPackagesRequest) (*registryv1.GetRepositoryCachedPackagesResponse, error) {
	_, repo, err := s.authorizeRepoMember(ctx, req.GetRepositoryId())
	if err != nil {
		return nil, err
	}
	rows, err := s.repository.ListCachedPackages(ctx, repo.Id)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to list cached packages"))
	}
	resp := &registryv1.GetRepositoryCachedPackagesResponse{}
	for _, row := range rows {
		resp.Packages = append(resp.Packages, cachedPackageProto(row))
	}
	return resp, nil
}

func (s *service) authorizeCacheOwner(ctx context.Context, id string) (*RepositoryDTO, error) {
	userId, err := authentication.MustGetUserID(ctx)
	if err != nil {
		return nil, err
	}
	repo, err := s.repository.GetRepositoryById(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorization.IsUserOwner(ctx, s.orgRepo, repo.OrganizationId, userId); err != nil {
		return nil, err
	}
	if !repo.ManagedByBuf {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("package caching requires a Buf-managed repository"))
	}
	return repo, nil
}

func (s *service) syncPackage(ctx context.Context, repo *RepositoryDTO, name, ref string) (*registryv1.CachedPackage, error) {
	if s.cfg != nil && s.cfg.SdkGeneration.OfflineMode {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("cannot contact the BSR in offline mode"))
	}
	row, err := s.bufCache.CachePackage(ctx, repo.OrganizationId, repo.Id, name, ref)
	if err != nil {
		zap.L().Warn("BSR package sync failed", zap.String("repositoryId", repo.Id), zap.String("module", name), zap.Error(err))
		return nil, connect.NewError(connect.CodeUnavailable, fmt.Errorf("failed to cache %s; check the module, ref and BSR access", name))
	}
	return cachedPackageProto(*row), nil
}

func (s *service) CacheRepositoryPackage(ctx context.Context, req *registryv1.CacheRepositoryPackageRequest) (*registryv1.CachedPackage, error) {
	repo, err := s.authorizeCacheOwner(ctx, req.GetRepositoryId())
	if err != nil {
		return nil, err
	}
	return s.syncPackage(ctx, repo, req.GetModuleName(), req.GetRef())
}

func (s *service) RefreshRepositoryCachedPackage(ctx context.Context, req *registryv1.RefreshRepositoryCachedPackageRequest) (*registryv1.CachedPackage, error) {
	repo, err := s.authorizeCacheOwner(ctx, req.GetRepositoryId())
	if err != nil {
		return nil, err
	}
	row, err := s.repository.GetCachedPackageById(ctx, repo.Id, req.GetPackageId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to read cached package"))
	}
	if row == nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("cached package not found"))
	}
	return s.syncPackage(ctx, repo, row.ModuleName, row.Ref)
}

func (s *service) DeleteRepositoryCachedPackage(ctx context.Context, req *registryv1.DeleteRepositoryCachedPackageRequest) error {
	repo, err := s.authorizeCacheOwner(ctx, req.GetRepositoryId())
	if err != nil {
		return err
	}
	if err := s.repository.DeleteCachedPackage(ctx, repo.Id, req.GetPackageId()); err != nil {
		return connect.NewError(connect.CodeInternal, errors.New("failed to delete cached package"))
	}
	return nil
}

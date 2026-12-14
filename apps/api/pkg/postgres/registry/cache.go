package registry

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hasir/api/internal/registry"
	"hasir/api/pkg/sdkgenerator"
)

const cachedPackageColumns = `id, repository_id, module_name, ref, commit_hash, digest,
	transitive_deps, source, status, error_message, last_synced_at`

func (r *PgRepository) ListCachedPackages(ctx context.Context, repositoryId string) ([]registry.CachedPackageDTO, error) {
	rows, err := r.connectionPool.Query(ctx, `SELECT `+cachedPackageColumns+`
		FROM repository_cached_packages WHERE repository_id = $1 ORDER BY module_name, ref`, repositoryId)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[registry.CachedPackageDTO])
}

func (r *PgRepository) cachedPackage(ctx context.Context, query string, args ...any) (*registry.CachedPackageDTO, error) {
	rows, err := r.connectionPool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	row, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[registry.CachedPackageDTO])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return row, err
}

func (r *PgRepository) GetCachedPackageById(ctx context.Context, repositoryId, packageId string) (*registry.CachedPackageDTO, error) {
	return r.cachedPackage(ctx, `SELECT `+cachedPackageColumns+`
		FROM repository_cached_packages WHERE repository_id = $1 AND id = $2`, repositoryId, packageId)
}

func (r *PgRepository) FindOrgSeedPackage(ctx context.Context, organizationId, repositoryId, name, ref string) (*registry.CachedPackageDTO, error) {
	return r.cachedPackage(ctx, `SELECT `+cachedPackageColumns+` FROM repository_cached_packages
		WHERE module_name = $3 AND ref = $4 AND status = 'cached' AND repository_id <> $2
		AND repository_id IN (
			SELECT sibling.id FROM repositories sibling
			JOIN repositories target ON target.organization_id = sibling.organization_id
			WHERE target.id = $2 AND target.organization_id = $1
			AND target.deleted_at IS NULL AND sibling.deleted_at IS NULL
		) ORDER BY last_synced_at DESC NULLS LAST, id LIMIT 1`, organizationId, repositoryId, name, ref)
}

func (r *PgRepository) UpsertCachedPackage(ctx context.Context, p registry.CachedPackageDTO) (*registry.CachedPackageDTO, error) {
	if p.Id == "" {
		p.Id = uuid.NewString()
	}
	if p.TransitiveDeps == nil {
		p.TransitiveDeps = []sdkgenerator.CachedModule{}
	}
	return r.cachedPackage(ctx, `INSERT INTO repository_cached_packages AS old (`+cachedPackageColumns+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (repository_id, module_name, ref) DO UPDATE SET
			commit_hash = excluded.commit_hash, digest = excluded.digest, transitive_deps = excluded.transitive_deps,
			source = CASE WHEN excluded.source = 'auto' AND old.digest = excluded.digest
				THEN old.source ELSE excluded.source END,
			status = excluded.status, error_message = excluded.error_message,
			last_synced_at = excluded.last_synced_at, updated_at = NOW()
		RETURNING `+cachedPackageColumns, p.Id, p.RepositoryId, p.ModuleName, p.Ref, p.Commit, p.Digest,
		p.TransitiveDeps, p.Source, p.Status, p.ErrorMessage, p.LastSyncedAt)
}

func (r *PgRepository) DeleteCachedPackage(ctx context.Context, repositoryId, packageId string) error {
	_, err := r.connectionPool.Exec(ctx, `DELETE FROM repository_cached_packages WHERE repository_id = $1 AND id = $2`, repositoryId, packageId)
	return err
}

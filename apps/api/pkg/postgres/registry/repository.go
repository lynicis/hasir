package registry

import (
	"context"
	"errors"
	"fmt"
	"html"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"hasir/api/internal/registry"
	"hasir/api/internal/resourceslug"
	"hasir/api/pkg/config"
	"hasir/api/pkg/postgres"
)

var (
	ErrRepositoryAlreadyExists = connect.NewError(connect.CodeAlreadyExists, errors.New("repository already exists"))
	ErrRepositoryNotFound      = connect.NewError(connect.CodeNotFound, errors.New("repository not found"))
	ErrFailedAcquireConnection = connect.NewError(connect.CodeInternal, errors.New("failed to acquire connection"))
	ErrUniqueViolationCode     = "23505"
)

const repositoryWithOrganization = `SELECT r.*, COALESCE(o.slug, '') AS organization_slug
		FROM repositories r
		LEFT JOIN organizations o ON o.id = r.organization_id AND o.deleted_at IS NULL`

type PgRepository struct {
	connectionPool *pgxpool.Pool
	tracer         trace.Tracer
}

func NewPgRepository(
	cfg *config.Config,
	traceProvider *sdktrace.TracerProvider,
) *PgRepository {
	return NewPgRepositoryWithPool(postgres.MustNewPool(cfg, traceProvider), traceProvider)
}

func NewPgRepositoryWithPool(
	connectionPool *pgxpool.Pool,
	traceProvider *sdktrace.TracerProvider,
) *PgRepository {
	return &PgRepository{
		connectionPool: connectionPool,
		tracer:         postgres.NewTracer(traceProvider, "RepositoryPostgreSQLRepository"),
	}
}

func (r *PgRepository) GetConnectionPool() *pgxpool.Pool {
	return r.connectionPool
}

func (r *PgRepository) GetTracer() trace.Tracer {
	return r.tracer
}

func (r *PgRepository) CreateRepository(ctx context.Context, repo *registry.RepositoryDTO) error {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "CreateRepository", trace.WithAttributes(attribute.KeyValue{
		Key:   "newRepository",
		Value: attribute.StringValue(fmt.Sprintf("%+v", repo)),
	}))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return ErrFailedAcquireConnection
	}
	defer connection.Release()

	now := time.Now().UTC()
	sql := `INSERT INTO repositories (id, name, created_by, organization_id, path, visibility, managed_by_buf, created_at, updated_at, slug)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
	// The service escapes names for storage. Normalize the original display name.
	base := resourceslug.Base(html.UnescapeString(repo.Name), "repository", "repo-")
	for ordinal := 1; ; ordinal++ {
		slug := base
		if ordinal > 1 {
			slug = fmt.Sprintf("%s--%d", base, ordinal)
		}
		if _, err = connection.Exec(ctx, sql,
			repo.Id,
			repo.Name,
			repo.CreatedBy,
			repo.OrganizationId,
			repo.Path,
			repo.Visibility,
			repo.ManagedByBuf,
			now,
			&now,
			slug,
		); err == nil {
			repo.Slug = slug
			return nil
		}

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == ErrUniqueViolationCode {
			if pgErr.ConstraintName == "idx_repositories_organization_slug" {
				continue
			}
			span.RecordError(err)
			return ErrRepositoryAlreadyExists
		}
		span.RecordError(err)
		return connect.NewError(
			connect.CodeInternal,
			errors.New("failed to execute insert repository query"),
		)
	}
}

func (r *PgRepository) GetRepositoryByName(ctx context.Context, name string) (*registry.RepositoryDTO, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetRepositoryByName", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "name",
			Value: attribute.StringValue(name),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return nil, ErrFailedAcquireConnection
	}
	defer connection.Release()

	sql := repositoryWithOrganization + " WHERE r.name = $1 AND r.deleted_at IS NULL"

	var rows pgx.Rows
	rows, err = connection.Query(ctx, sql, name)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to query repository by name"))
	}
	defer rows.Close()

	var repo registry.RepositoryDTO
	repo, err = pgx.CollectOneRow[registry.RepositoryDTO](rows, pgx.RowToStructByName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRepositoryNotFound
		}

		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to collect row"))
	}

	return &repo, nil
}

func (r *PgRepository) GetRepositories(ctx context.Context, page, pageSize int) (*[]registry.RepositoryDTO, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetRepositories", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "page",
			Value: attribute.IntValue(page),
		},
		attribute.KeyValue{
			Key:   "pageSize",
			Value: attribute.IntValue(pageSize),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return nil, ErrFailedAcquireConnection
	}
	defer connection.Release()

	offset := (page - 1) * pageSize
	sql := repositoryWithOrganization + " WHERE r.deleted_at IS NULL ORDER BY r.created_at DESC LIMIT $1 OFFSET $2"

	var rows pgx.Rows
	rows, err = connection.Query(ctx, sql, pageSize, offset)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to query repositories"))
	}
	defer rows.Close()

	repos, err := pgx.CollectRows[registry.RepositoryDTO](rows, pgx.RowToStructByName)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to collect rows"))
	}

	return &repos, nil
}

func (r *PgRepository) GetRepositoriesByUser(ctx context.Context, userId string, page, pageSize int) (*[]registry.RepositoryDTO, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetRepositoriesByUser", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "userId",
			Value: attribute.StringValue(userId),
		},
		attribute.KeyValue{
			Key:   "page",
			Value: attribute.IntValue(page),
		},
		attribute.KeyValue{
			Key:   "pageSize",
			Value: attribute.IntValue(pageSize),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return nil, ErrFailedAcquireConnection
	}
	defer connection.Release()

	offset := (page - 1) * pageSize
	sql := repositoryWithOrganization + `
		INNER JOIN organization_members m ON m.organization_id = r.organization_id
		WHERE m.user_id = $1 AND r.deleted_at IS NULL
		ORDER BY r.created_at DESC
		LIMIT $2 OFFSET $3`

	rows, err := connection.Query(ctx, sql, userId, pageSize, offset)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to query repositories by user"))
	}
	defer rows.Close()

	repos, err := pgx.CollectRows[registry.RepositoryDTO](rows, pgx.RowToStructByName)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to collect repositories by user rows"))
	}

	return &repos, nil
}

func (r *PgRepository) GetRepositoriesByOrganizationId(ctx context.Context, organizationId string) (*[]registry.RepositoryDTO, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetRepositoriesByOrganizationId", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "organization_id",
			Value: attribute.StringValue(organizationId),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return nil, ErrFailedAcquireConnection
	}
	defer connection.Release()

	sql := repositoryWithOrganization + " WHERE r.organization_id = $1 AND r.deleted_at IS NULL"

	rows, err := connection.Query(ctx, sql, organizationId)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to query repositories by organization id"))
	}
	defer rows.Close()

	repos, err := pgx.CollectRows[registry.RepositoryDTO](rows, pgx.RowToStructByName)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to collect rows"))
	}

	return &repos, nil
}

func (r *PgRepository) GetRepositoriesCount(ctx context.Context) (int, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetRepositoriesCount")
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return 0, ErrFailedAcquireConnection
	}
	defer connection.Release()

	sql := "SELECT COUNT(*) FROM repositories WHERE deleted_at IS NULL"

	var count int
	err = connection.QueryRow(ctx, sql).Scan(&count)
	if err != nil {
		span.RecordError(err)
		return 0, connect.NewError(connect.CodeInternal, errors.New("failed to count repositories"))
	}

	return count, nil
}

func (r *PgRepository) GetRepositoriesByUserCount(ctx context.Context, userId string) (int, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetRepositoriesByUserCount", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "userId",
			Value: attribute.StringValue(userId),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return 0, ErrFailedAcquireConnection
	}
	defer connection.Release()

	sql := `
		SELECT COUNT(*)
		FROM repositories r
		INNER JOIN organization_members m ON m.organization_id = r.organization_id
		WHERE m.user_id = $1 AND r.deleted_at IS NULL`

	var count int
	err = connection.QueryRow(ctx, sql, userId).Scan(&count)
	if err != nil {
		span.RecordError(err)
		return 0, connect.NewError(connect.CodeInternal, errors.New("failed to count repositories by user"))
	}

	return count, nil
}

func (r *PgRepository) GetRepositoriesByUserAndOrganization(ctx context.Context, userId, organizationId string, page, pageSize int) (*[]registry.RepositoryDTO, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetRepositoriesByUserAndOrganization", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "userId",
			Value: attribute.StringValue(userId),
		},
		attribute.KeyValue{
			Key:   "organizationId",
			Value: attribute.StringValue(organizationId),
		},
		attribute.KeyValue{
			Key:   "page",
			Value: attribute.IntValue(page),
		},
		attribute.KeyValue{
			Key:   "pageSize",
			Value: attribute.IntValue(pageSize),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return nil, ErrFailedAcquireConnection
	}
	defer connection.Release()

	offset := (page - 1) * pageSize
	sql := repositoryWithOrganization + `
		INNER JOIN organization_members m ON m.organization_id = r.organization_id
		WHERE m.user_id = $1 AND r.organization_id = $2 AND r.deleted_at IS NULL
		ORDER BY r.created_at DESC
		LIMIT $3 OFFSET $4`

	rows, err := connection.Query(ctx, sql, userId, organizationId, pageSize, offset)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to query repositories by user and organization"))
	}
	defer rows.Close()

	repos, err := pgx.CollectRows[registry.RepositoryDTO](rows, pgx.RowToStructByName)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to collect repositories by user and organization rows"))
	}

	return &repos, nil
}

func (r *PgRepository) GetRepositoriesByUserAndOrganizationCount(ctx context.Context, userId, organizationId string) (int, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetRepositoriesByUserAndOrganizationCount", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "userId",
			Value: attribute.StringValue(userId),
		},
		attribute.KeyValue{
			Key:   "organizationId",
			Value: attribute.StringValue(organizationId),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return 0, ErrFailedAcquireConnection
	}
	defer connection.Release()

	sql := `
		SELECT COUNT(*)
		FROM repositories r
		INNER JOIN organization_members m ON m.organization_id = r.organization_id
		WHERE m.user_id = $1 AND r.organization_id = $2 AND r.deleted_at IS NULL`

	var count int
	err = connection.QueryRow(ctx, sql, userId, organizationId).Scan(&count)
	if err != nil {
		span.RecordError(err)
		return 0, connect.NewError(connect.CodeInternal, errors.New("failed to count repositories by user and organization"))
	}

	return count, nil
}

func (r *PgRepository) GetRepositoryById(ctx context.Context, id string) (*registry.RepositoryDTO, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetRepositoryById", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "id",
			Value: attribute.StringValue(id),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return nil, ErrFailedAcquireConnection
	}
	defer connection.Release()

	sql := repositoryWithOrganization + " WHERE r.id = $1 AND r.deleted_at IS NULL"

	var rows pgx.Rows
	rows, err = connection.Query(ctx, sql, id)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to query repository by id"))
	}
	defer rows.Close()

	var repo registry.RepositoryDTO
	repo, err = pgx.CollectOneRow[registry.RepositoryDTO](rows, pgx.RowToStructByName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRepositoryNotFound
		}

		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to collect row"))
	}

	return &repo, nil
}

func (r *PgRepository) GetRepositoryBySlug(ctx context.Context, organizationSlug, repositorySlug string) (*registry.RepositoryDTO, error) {
	ctx, span := r.tracer.Start(ctx, "GetRepositoryBySlug")
	defer span.End()

	const query = repositoryWithOrganization + `
		WHERE o.slug = $1 AND r.slug = $2 AND r.deleted_at IS NULL`
	rows, err := r.connectionPool.Query(ctx, query, organizationSlug, repositorySlug)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to query repository by slug"))
	}
	defer rows.Close()

	repo, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[registry.RepositoryDTO])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRepositoryNotFound
	}
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to collect row"))
	}
	return &repo, nil
}

func (r *PgRepository) UpdateRepository(ctx context.Context, repo *registry.RepositoryDTO) error {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "UpdateRepository", trace.WithAttributes(attribute.KeyValue{
		Key:   "repository",
		Value: attribute.StringValue(fmt.Sprintf("%+v", repo)),
	}))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return ErrFailedAcquireConnection
	}
	defer connection.Release()

	now := time.Now().UTC()
	sql := `UPDATE repositories
			SET name = $1, visibility = $2, managed_by_buf = $3, updated_at = $4
			WHERE id = $5 AND deleted_at IS NULL`

	result, err := connection.Exec(ctx, sql, repo.Name, repo.Visibility, repo.ManagedByBuf, &now, repo.Id)
	if err != nil {
		span.RecordError(err)

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == ErrUniqueViolationCode {
				return ErrRepositoryAlreadyExists
			}
			return connect.NewError(connect.CodeInternal, err)
		}

		return connect.NewError(connect.CodeInternal, errors.New("failed to execute update repository query"))
	}

	if result.RowsAffected() == 0 {
		return ErrRepositoryNotFound
	}

	return nil
}

func (r *PgRepository) DeleteRepository(ctx context.Context, id string) error {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "DeleteRepository", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "id",
			Value: attribute.StringValue(id),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return ErrFailedAcquireConnection
	}
	defer connection.Release()

	now := time.Now().UTC()
	sql := `UPDATE repositories
			SET deleted_at = $1
			WHERE id = $2 AND deleted_at IS NULL`

	result, err := connection.Exec(ctx, sql, &now, id)
	if err != nil {
		span.RecordError(err)
		return connect.NewError(
			connect.CodeInternal,
			errors.New("failed to execute delete repository query"),
		)
	}

	if result.RowsAffected() == 0 {
		return ErrRepositoryNotFound
	}

	return nil
}

func (r *PgRepository) DeleteRepositoriesByOrganizationId(ctx context.Context, organizationId string) error {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "DeleteRepositoriesByOrganizationId", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "organizationId",
			Value: attribute.StringValue(organizationId),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return ErrFailedAcquireConnection
	}
	defer connection.Release()

	now := time.Now().UTC()
	sql := `UPDATE repositories
			SET deleted_at = $1
			WHERE organization_id = $2 AND deleted_at IS NULL`

	_, err = connection.Exec(ctx, sql, &now, organizationId)
	if err != nil {
		span.RecordError(err)
		return connect.NewError(
			connect.CodeInternal,
			errors.New("failed to execute batch delete repositories query"),
		)
	}

	return nil
}

func (r *PgRepository) UpdateSdkPreferences(
	ctx context.Context,
	repositoryId string,
	preferences []registry.SdkPreferencesDTO,
) error {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "UpdateSdkPreferences", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "repositoryId",
			Value: attribute.StringValue(repositoryId),
		},
		attribute.KeyValue{
			Key:   "preferences",
			Value: attribute.StringValue(fmt.Sprintf("%+v", preferences)),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return ErrFailedAcquireConnection
	}
	defer connection.Release()

	tx, err := connection.Begin(ctx)
	if err != nil {
		span.RecordError(err)
		return connect.NewError(connect.CodeInternal, errors.New("failed to begin transaction"))
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	now := time.Now().UTC()
	upsertSQL := `
		INSERT INTO sdk_preferences (id, repository_id, sdk, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (repository_id, sdk)
		DO UPDATE SET
			status = EXCLUDED.status,
			updated_at = EXCLUDED.updated_at`

	for _, pref := range preferences {
		_, err = tx.Exec(ctx, upsertSQL,
			pref.Id,
			repositoryId,
			string(pref.Sdk),
			pref.Status,
			now,
			&now,
		)
		if err != nil {
			span.RecordError(err)
			return connect.NewError(
				connect.CodeInternal,
				errors.New("failed to upsert sdk preference"),
			)
		}
	}

	if err = tx.Commit(ctx); err != nil {
		span.RecordError(err)
		return connect.NewError(connect.CodeInternal, errors.New("failed to commit transaction"))
	}

	return nil
}

func (r *PgRepository) GetSdkPreferences(
	ctx context.Context,
	repositoryId string,
) ([]registry.SdkPreferencesDTO, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetSdkPreferences", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "repositoryId",
			Value: attribute.StringValue(repositoryId),
		},
	))
	defer span.End()

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return nil, ErrFailedAcquireConnection
	}
	defer connection.Release()

	sql := "SELECT * FROM sdk_preferences WHERE repository_id = $1"

	rows, err := connection.Query(ctx, sql, repositoryId)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(
			connect.CodeInternal,
			errors.New("failed to query sdk preferences"),
		)
	}
	defer rows.Close()

	preferences, err := pgx.CollectRows[registry.SdkPreferencesDTO](rows, pgx.RowToStructByName)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(
			connect.CodeInternal,
			errors.New("failed to collect sdk preferences rows"),
		)
	}

	return preferences, nil
}

func (r *PgRepository) GetSdkPreferencesByRepositoryIds(
	ctx context.Context,
	repositoryIds []string,
) (map[string][]registry.SdkPreferencesDTO, error) {
	var span trace.Span
	ctx, span = r.tracer.Start(ctx, "GetSdkPreferencesByRepositoryIds", trace.WithAttributes(
		attribute.KeyValue{
			Key:   "repositoryCount",
			Value: attribute.IntValue(len(repositoryIds)),
		},
	))
	defer span.End()

	if len(repositoryIds) == 0 {
		return make(map[string][]registry.SdkPreferencesDTO), nil
	}

	connection, err := r.connectionPool.Acquire(ctx)
	if err != nil {
		return nil, ErrFailedAcquireConnection
	}
	defer connection.Release()

	sql := "SELECT * FROM sdk_preferences WHERE repository_id = ANY($1)"

	rows, err := connection.Query(ctx, sql, repositoryIds)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(
			connect.CodeInternal,
			errors.New("failed to query sdk preferences"),
		)
	}
	defer rows.Close()

	preferences, err := pgx.CollectRows[registry.SdkPreferencesDTO](rows, pgx.RowToStructByName)
	if err != nil {
		span.RecordError(err)
		return nil, connect.NewError(
			connect.CodeInternal,
			errors.New("failed to collect sdk preferences rows"),
		)
	}

	preferencesMap := make(map[string][]registry.SdkPreferencesDTO)
	for _, pref := range preferences {
		preferencesMap[pref.RepositoryId] = append(preferencesMap[pref.RepositoryId], pref)
	}

	return preferencesMap, nil
}

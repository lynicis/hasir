CREATE TABLE repository_cached_packages (
    id VARCHAR(36) PRIMARY KEY,
    repository_id VARCHAR(36) NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    module_name TEXT NOT NULL,
    ref TEXT NOT NULL DEFAULT '',
    commit_hash TEXT NOT NULL DEFAULT '',
    digest TEXT NOT NULL DEFAULT '',
    transitive_deps JSONB NOT NULL DEFAULT '[]'::jsonb,
    source VARCHAR(16) NOT NULL DEFAULT 'auto',
    status VARCHAR(16) NOT NULL DEFAULT 'cached',
    error_message TEXT,
    last_synced_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_repo_cached_pkg UNIQUE (repository_id, module_name, ref),
    CONSTRAINT chk_repo_cached_pkg_source CHECK (source IN ('auto', 'manual', 'seeded')),
    CONSTRAINT chk_repo_cached_pkg_status CHECK (status IN ('cached', 'syncing', 'failed'))
);

CREATE INDEX idx_repo_cached_packages_repo_id ON repository_cached_packages(repository_id);
CREATE INDEX idx_repo_cached_packages_module_ref ON repository_cached_packages(module_name, ref);

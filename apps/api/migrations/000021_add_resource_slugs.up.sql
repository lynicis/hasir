ALTER TABLE organizations ADD COLUMN slug TEXT;
ALTER TABLE repositories ADD COLUMN slug TEXT;

CREATE FUNCTION pg_temp.resource_slug_base(display_name TEXT, fallback TEXT, uuid_prefix TEXT)
RETURNS TEXT LANGUAGE SQL IMMUTABLE AS $$
    SELECT CASE
        WHEN base = '' THEN fallback
        WHEN base COLLATE "C" ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
            THEN uuid_prefix || base
        ELSE base
    END
    FROM (
        SELECT rtrim(left(btrim(regexp_replace(lower(display_name COLLATE "C"), '[^a-z0-9]+', '-', 'g'), '-'), 42), '-') AS base
    ) AS normalized;
$$;

WITH bases AS (
    SELECT id, created_at, pg_temp.resource_slug_base(name, 'organization', 'org-') AS base
    FROM organizations
), ranked AS (
    SELECT id, base, row_number() OVER (PARTITION BY base ORDER BY created_at, id COLLATE "C") AS ordinal
    FROM bases
)
UPDATE organizations AS o
SET slug = CASE WHEN ranked.ordinal = 1 THEN ranked.base ELSE ranked.base || '--' || ranked.ordinal END
FROM ranked WHERE ranked.id = o.id;

WITH bases AS (
    SELECT id, organization_id, created_at, pg_temp.resource_slug_base(
        -- Decode Go's html.EscapeString output once by replacing &amp; last.
        replace(replace(replace(replace(replace(name,
            '&lt;', '<'), '&gt;', '>'), '&#34;', '"'), '&#39;', ''''), '&amp;', '&'),
        'repository', 'repo-'
    ) AS base
    FROM repositories
), ranked AS (
    SELECT id, base, row_number() OVER (PARTITION BY organization_id, base ORDER BY created_at, id COLLATE "C") AS ordinal
    FROM bases
)
UPDATE repositories AS r
SET slug = CASE WHEN ranked.ordinal = 1 THEN ranked.base ELSE ranked.base || '--' || ranked.ordinal END
FROM ranked WHERE ranked.id = r.id;

DROP FUNCTION pg_temp.resource_slug_base(TEXT, TEXT, TEXT);

ALTER TABLE organizations ALTER COLUMN slug SET NOT NULL,
    ADD CONSTRAINT organizations_slug_shape CHECK (
        slug COLLATE "C" ~ '^[a-z0-9]+(-[a-z0-9]+)*(--([2-9]|[1-9][0-9]+))?$'
        AND length(split_part(slug, '--', 1)) <= 42
    );
ALTER TABLE repositories ALTER COLUMN slug SET NOT NULL,
    ADD CONSTRAINT repositories_slug_shape CHECK (
        slug COLLATE "C" ~ '^[a-z0-9]+(-[a-z0-9]+)*(--([2-9]|[1-9][0-9]+))?$'
        AND length(split_part(slug, '--', 1)) <= 42
    );

CREATE UNIQUE INDEX idx_organizations_slug ON organizations (slug);
CREATE UNIQUE INDEX idx_repositories_organization_slug ON repositories (organization_id, slug);

# Proposal

## Why

Hasir puts UUIDs in dashboard links and Git remotes, so users cannot tell which organization or repository a URL points to without opening it. Readable paths such as `acme/payments` make links easier to recognize and share without changing resource identity.

## What Changes

- Give organizations and repositories stable, name-derived slugs. Organization slugs are unique across Hasir; repository slugs are unique within their organization. Display-name edits do not change slugs.
- Use readable paths in dashboard navigation and in the HTTPS and SSH clone URLs shown by the dashboard. Existing UUID bookmarks and Git remotes continue to work.
- Backfill existing rows, including soft-deleted rows so their paths cannot be reassigned by normal app operations. Resolve readable paths to UUIDs before accessing existing data or Git storage.

## Capabilities

### New Capabilities

- `resource-addressing`: Stable readable organization and repository paths for dashboard navigation and Git access, with legacy UUID compatibility.

### Modified Capabilities

## Impact

- **API and Dashboard**: PostgreSQL slug migration, authorized dashboard path resolution, dashboard links and route entry points, and Git routing for both transports. No landing or shared UI package changes.
- **Protobuf**: Backward-compatible response fields supply link metadata. Existing RPC inputs and ID fields keep their UUID semantics. No breaking schema change.
- **Build pipeline**: Generate Go and TypeScript protobuf bindings from the checked-out schemas before CI checks and app image builds. Keep regenerated bindings out of this change.
- No new dependencies, environment variables, or secrets.

## Non-goals

- Replacing UUID primary keys, foreign keys, or Git storage directory names.
- Supporting slug arguments in existing RPCs, moving SDK or generated documentation endpoints, or changing visibility or access rules.
- User-editable slugs, slug regeneration on rename, or a dashboard redesign.

## Implementation Branch

`lynicis/human-readable-id`

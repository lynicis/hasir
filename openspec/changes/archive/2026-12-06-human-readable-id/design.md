# Design

## Context

See `proposal.md` for motivation. `organization.service` and `registry.service` mint UUIDs. PostgreSQL uses them as keys, stores the bare repo path, and feeds list and search results to the dashboard. Dashboard route parameters currently double as RPC inputs. Git handlers derive disk paths from remote paths; the ref-update lock and post-push SDK trigger also use the disk path. A readable address must not become an internal identity or a disk path.

## Goals / Non-Goals

**Goals:** Resolve exactly one active resource for each readable address and keep existing UUID callers working during the transition.

**Non-Goals:** No name uniqueness change, slug editor, Git directory move, new config, or changes to SDK/documentation endpoint contracts.

## Decisions

### Stable Slug Allocation

- Add `slug` to `organizations` and `repositories` in `000021_add_resource_slugs.{up,down}.sql`. Apply non-null and shape checks, a unique organization slug index, and a unique `(organization_id, slug)` repository index. Include soft-deleted rows in uniqueness, but exclude deleted resources and deleted parents from readable lookup. Full indexes prevent a new resource from taking a soft-deleted resource's URL.
- Normalize the original display name to ASCII lowercase, replace runs of characters outside `[a-z0-9]` with one hyphen, trim hyphens, and cap the base at 42 characters, trimming a final hyphen again. Use `organization` or `repository` for an empty base; prefix a UUID-shaped base with `org-` or `repo-`. For registry names, normalize raw input on create and decode the existing stored HTML escaping once during backfill. Assert SQL and Go parity with fixtures. Reserve `--N` (N starts at 2) for collisions so a literal name cannot produce an allocator's suffix.
- Backfill each scope/base group by `(created_at, id)` in the migration, including tombstones. Use set-based updates, not row-by-row writes that repeatedly refresh `search_items`. Allocate on the database insert using the scope's unique index: try the base, then advance the suffix on that index's conflict only. Do not treat unrelated errors as a slug collision. The allocation is part of the insert for one resource UUID, not a second write. If a create already exists under that UUID, a retry cannot allocate another slug; keep existing RPC duplicate and idempotency behavior, including independent unkeyed creates. Existing updates never set the slug, including on rename.
- In Go, add slug data and lookup methods at the organization/registry DTO and PostgreSQL repository layers. For reads that already join the organization, project its slug once; add a scoped join for other repository reads. Keep the `search_items` view and existing search ordering and membership filters; join the live resource and parent rows in the result projection for slug fields without changing pagination or introducing per-row calls. Audit explicit column lists and `RowToStructByName` projections together. Move neither primary keys nor existing storage paths.

### Dashboard Route Resolution

- Add response-only `slug` to `organization.v1.Organization` and response-only `slug` and `organization_slug` to `registry.v1.Repository` with unused field numbers. Populate detail, listing, and search responses. Keep existing fields and RPC request formats; this is an additive, backward-compatible protobuf change. Regenerate with `make proto`, check lint and breaking detection, and do not commit `packages/proto/gen/`.
- Register a narrow API handler in `main.go` for authenticated `GET /resource-addresses/organizations/<slug>` and `GET /resource-addresses/repositories/<org-slug>/<repo-slug>`. Authenticate with `authentication.ParseBearerHeader` like the existing Docs handler, then resolve via PostgreSQL and use the existing organization membership check before returning UUIDs. Unauthenticated callers get 401; unknown, deleted and inaccessible addresses get the same 404. Return only the UUIDs needed for routing. This keeps slugs out of existing RPC requests and avoids resolving private addresses in client-side lists.
- Server route wrappers use the Dashboard session bearer token, following the Docs proxy pattern, to resolve slugs without caching identity lookups across sessions. Legacy route wrappers pass UUIDs directly to the same page components. Resource RPCs, permission checks, docs fetches and cache keys take UUIDs, not raw route params. Reuse the existing Connect clients for data and mutations.

### Protobuf Build Inputs

- The current clean checkout contains tracked bindings, and affected CI checks and container builds can consume them without regenerating them. Local verification alone would conceal that stale-input path. Generate in the checkout using the existing `make proto` configuration before affected CI lint, test and build commands and before app image builds (release, container security scan, and the local Docker target). Reuse the existing Go, Bun and Buf versions/tooling. A build must not depend on the checked-in bindings containing the new fields, and generated changes must not be committed. Removing the historical tracked files is outside this change.

### Dashboard Navigation and Clone URLs

- Make `/organization/<slug>` and `/repositories/<org-slug>/<repo-slug>` the paths emitted by Dashboard cards, `SearchDropdown`, repository rows, and detail navigation. Reuse the organization route tree by distinguishing UUID-shaped IDs from slugs. Keep the old singular `/repository/<uuid>` tree as an entry point to the same client feature components; the plural prefix avoids collisions with the existing repository tab segments. Preserve default tabs, nested tabs, role-gated controls and layout. Derive active tabs from the matched tab segment, not substring matching on a slug. Keep UUID URL generation as a fallback only when an older API response lacks slug data.
- Keep visuals and interactions from root `DESIGN.md` → **Feature Components** (Dashboard, Search Dropdown, Organization Detail, Repository Detail, Clone URLs) and **Route Structure**. The server wrappers resolve addresses; the existing client shells, forms, and `CloneUrls` own navigation and interactions. `CloneUrls` substitutes `/git/<org-slug>/<repo-slug>.git` for HTTPS and `/<org-slug>/<repo-slug>.git` for SSH without changing host/port selection or the copy control. Update the SSH configuration example; UUID SDK and generated documentation links stay unchanged.

### Shared Git Address Resolution

- HTTP `handler_git_http.go` separates repository addressing from the allowlisted Git protocol endpoints (`info/refs`, `git-upload-pack`, `git-receive-pack`). SSH `handler_git_ssh.go` uses the same resolver after parsing the existing Git command and its single path argument. Retain the current one-segment legacy address (including optional `.git`) and require `.git` for the new two-segment address. Reject malformed segments before lookup. Resolve the pair in one scoped query; never pass either public slug to Git or use it as a filesystem component.
- Keep existing HTTP and SSH authentication, operation-specific authorization, request/response streaming, per-repo locking and SDK triggering. Feed the resolved UUID-based path to the same authorization and Git execution path used by UUID remotes. If the transport call sites need to change execution wiring, route their existing streaming through `sdkgenerator.CommandRunner` with stdin/stdout/stderr and the same lock and wait boundaries. Keep malformed paths and failed lookups out of Git execution; report unavailable readable repositories through the transport's normal failure path without revealing cross-tenant existence.

## Risks / Trade-offs

- **Rename leaves an older-looking slug** → The stable link is more valuable than matching future display names. Render the current display name in the UI.
- **Normalization collisions and concurrent creation** → Reserve the suffix separator, enforce database uniqueness, and retry conflicts against the relevant index. Backfill fixtures include case, punctuation, non-ASCII names, UUID-like names, and soft deletes.
- **One path resolves to the wrong tenant or role** → Look up the slug pair together and run the same membership and read/write checks as on the resolved resource. Verify that both addresses hit the same repo, lock and SDK job identity.

## Migration Plan

1. Back up PostgreSQL. In a maintenance window, stop old API writers before running the migration. Apply the migration from the new API release, verify slug coverage and unchanged UUIDs and storage paths, then bring the new API up before deploying the dashboard. Old dashboards can continue using UUID paths against the new API.
2. Before exposing readable links, rollback can run the `000021` down migration and restore the old API and Dashboard. The down migration drops only slug data, constraints and indexes. After publication, prefer rolling back the Dashboard alone or fixing forward on the API: dropping the slug data removes readable URLs, and regenerating from later display names can change assignments. Preserve and restore the exact slug assignments if a later rollback/recovery must re-enable those same links.

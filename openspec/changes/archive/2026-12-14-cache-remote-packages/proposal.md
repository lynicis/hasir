# Proposal

## Implementation Branch

`lynicis/cache-remote-packages`

## Why

Buf-managed SDK and documentation generation currently contacts `buf.build` on every unlocked build (via `buf dep update` and `remote:` plugins), slowing repetitive jobs and failing completely without internet access. Caching BSR modules with digest verification and running checksum-verified local plugins speeds up repeat builds and enables true offline SDK generation for existing and newly created repositories.

## What Changes

- Persist org-isolated `BUF_CACHE_DIR` storage on disk alongside a repository-scoped PostgreSQL table (`repository_cached_packages`) storing pinned module refs, commits, `b5:` digests, transitive graphs, and sync state.
- Synthesize ephemeral `buf.lock` files in temporary checkouts when cached digests are fresh or offline, with same-organization blob seeding so newly created repositories can generate SDKs offline without mutating user `buf.yaml` files.
- Extend `BufGenPlugin` to run local plugins (`local:` / `protoc_builtin:`) first whenever binary SHA-256 hashes match Hasir's pinned checksum manifest, falling back to `remote:` plugins online (or failing fast in offline/local mode).
- Add repository-scoped ConnectRPC endpoints on `RegistryService` and a Dashboard tab (`Cached Packages`) for listing, pre-caching, refreshing, and removing cached BSR modules.
- Bundle required `buf`, `protoc`, and local plugin binaries plus build-time SHA-256 checksums in `apps/api/Dockerfile`, persist cache volumes in Docker Compose and Helm, and make post-gen Go/JS dependency steps offline-safe.

## Capabilities

### New Capabilities
- `bsr-package-cache`: Repository-scoped BSR module caching, digest-verified lock synthesis, same-org offline seeding, user cache management (API and Dashboard), and checksum-verified local-first plugin execution.

### Modified Capabilities
- `proto-pipeline`: Allow ephemeral `buf.lock` synthesis from cached BSR digests during SDK and documentation generation while keeping repository `buf.yaml` and `buf.gen.yaml` byte-for-byte unchanged.

## Impact

- **Affected apps/packages**: `apps/api`, `apps/dashboard`, `packages/proto`, `deploy/docker`, `deploy/helm`. (`apps/landing` unaffected.)
- **Database migration**: Required — `000022_create_repository_cached_packages_table.{up,down}.sql` (registered in `apps/api/migrations_test.go`).
- **Protobuf schemas**: Touches `packages/proto/proto/registry/v1/registry.proto` with additive messages and RPCs only (**backward-compatible / non-breaking**).
- **Config & secrets**: Adds non-secret `SdkGenerationConfig` fields (`HASIR_SDKGENERATION_*` env vars: `CACHEPATH`, `CACHETTL`, `PLUGINMODE`, `PLUGINCHECKSUMSPATH`, `OFFLINEMODE`, `GOMODCACHEPATH`, `NPMCACHEPATH`). No new secrets; existing `bufToken` remains SOPS-encrypted and never hardcoded.

## Non-goals

- Vendoring BSR `.proto` trees for non-Buf (`managed_by_buf = false`) raw `protoc` repositories.
- Hosting a full BSR-compatible HTTP registry server or proxying external `buf push` workflows.
- Introducing a global instance super-admin role.

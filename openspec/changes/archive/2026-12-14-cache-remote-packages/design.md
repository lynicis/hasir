# Design

## Context

Buf-managed SDK and documentation generation in `apps/api/pkg/sdkgenerator` currently runs inside ephemeral `/tmp/hasir-sdk-gen-*` checkouts with no persistent `BUF_CACHE_DIR`, executes `buf dep update` on every repository without a committed `buf.lock`, and hardcodes `remote: buf.build/...` plugins in `hasir.buf.gen.yaml`. In addition, `apps/api/Dockerfile` currently ships only `git` and `ca-certificates` on Alpine without `buf`, `protoc`, or local `protoc-gen-*` plugins, and post-generation dependency installation (`service_sdk_deps.go`) invokes `go mod tidy` and `npx --yes depcheck` / `npm install` directly.

This design establishes persistent BSR module caching with cryptographic digest matching, repository-scoped cache management backed by PostgreSQL, same-organization offline blob seeding for newly created repositories, SHA-256 checksum-verified local-first codegen plugin execution, and offline-safe post-generation dependency handling.

## Goals / Non-Goals

**Goals:**
- Speed up repetitive Buf-managed SDK and documentation generation by avoiding redundant `buf dep update` and remote plugin round-trips.
- Enable end-to-end offline SDK and documentation generation for existing and newly created Buf-managed repositories when required BSR modules are cached in the repository or a sibling repository in the same organization.
- Preserve existing `buf.yaml` and `buf.gen.yaml` files untouched (`proto-pipeline` spec compliance).
- Give repository owners full visibility and control over cached BSR packages via ConnectRPC and the Dashboard UI.
- Verify both BSR module `b5:` digests and local plugin binary SHA-256 checksums before executing locally, falling back to remote when online.

**Non-Goals:**
- Caching/vendoring `.proto` files for non-Buf (`managed_by_buf = false`) raw `protoc` repositories.
- Implementing a BSR-compatible HTTP registry server or `buf push` proxy.
- Adding a global instance super-admin role.

## Decisions

### 1. Database Migration & Schema (PostgreSQL)

**Migration required:** Yes.
- Filename pattern: `apps/api/migrations/000022_create_repository_cached_packages_table.{up,down}.sql`
- Must be registered in `apps/api/migrations_test.go` (updating expected migration version from `21` to `22` and verifying schema, constraints, indexes, and rollback).

```sql
CREATE TABLE repository_cached_packages (
    id              VARCHAR(36) PRIMARY KEY,
    repository_id   VARCHAR(36) NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    module_name     TEXT NOT NULL,
    ref             TEXT NOT NULL DEFAULT '',
    commit_hash     TEXT NOT NULL DEFAULT '',
    digest          TEXT NOT NULL DEFAULT '',
    transitive_deps JSONB NOT NULL DEFAULT '[]'::jsonb,
    source          VARCHAR(16) NOT NULL DEFAULT 'auto',
    status          VARCHAR(16) NOT NULL DEFAULT 'cached',
    error_message   TEXT,
    last_synced_at  TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_repo_cached_pkg UNIQUE (repository_id, module_name, ref),
    CONSTRAINT chk_repo_cached_pkg_source CHECK (source IN ('auto', 'manual', 'seeded')),
    CONSTRAINT chk_repo_cached_pkg_status CHECK (status IN ('cached', 'syncing', 'failed'))
);

CREATE INDEX idx_repo_cached_packages_repo_id ON repository_cached_packages(repository_id);
CREATE INDEX idx_repo_cached_packages_module_ref ON repository_cached_packages(module_name, ref);
```

- `transitive_deps` stores an array of `{ "name": "...", "commit": "...", "digest": "b5:..." }` objects parsed from `buf.lock` + `buf dep graph`.
- `ON DELETE CASCADE` removes cached package rows automatically when a repository is deleted.

### 2. Disk Cache Layout & Org-Level Offline Seeding

- Each organization gets an isolated `BUF_CACHE_DIR` under `<sdkGeneration.cachePath>/<organizationId>/` so private BSR modules cached by Org A are never readable by Org B.
- Within an organization, sibling repositories share the same content-addressed Buf v3 blob directory (`v3/modules/b5/...`), avoiding duplicate disk storage for common modules such as `buf.build/googleapis/googleapis` and `buf.build/bufbuild/protovalidate`.
- `CommandRunner` (`apps/api/pkg/sdkgenerator/runner.go`) gains an environment-aware execution option (e.g. `EnvRunner` / `RunWithEnv` or `WithEnv` wrapper) so `BUF_CACHE_DIR`, `BUF_TOKEN`, `GOMODCACHE`, and `npm_config_cache` are injected per command without mutating process-global environment variables.

#### Resolution & Synthesis Flow (Hash Check B — BSR Digest)

1. **Repo ships `buf.yaml` + `buf.lock`:**
   - Run `buf generate` with `BUF_CACHE_DIR=<cachePath>/<orgId>`.
   - Buf cryptographically verifies every `b5:` digest in `buf.lock` against on-disk blobs. Matching digests hit disk with zero network traffic; missing/mismatched digests fetch from BSR when online.
   - After a successful run, parse `buf.lock` + offline `buf dep graph` and upsert entries into `repository_cached_packages` (`source = 'auto'`, `status = 'cached'`).
2. **Repo lacks `buf.lock` (unlocked `buf.yaml` or auto-generated `buf.yaml`):**
   - Extract declared `deps:` from `buf.yaml` (or resolved imports via `ResolveBsrModulesWithCustom`).
   - Query `repository_cached_packages` for the repository.
   - For any missing `(module_name, ref)`, query sibling repositories in the **same organization** (`GetOrgSeedPackage`) whose blob exists on disk in `<cachePath>/<orgId>` and has `status = 'cached'`; if found (when offline, or within `cacheTtl`), copy the row into this repository with `source = 'seeded'`.
   - If all required deps (and their transitive deps) have cached rows within `cacheTtl` (or `offlineMode = true`) **and** every `b5:` digest blob is present on disk:
     - Write a synthesized `buf.lock` (matching the workspace's `version: v2` or `v1` format) into the ephemeral `/tmp/hasir-sdk-gen-*` workspace and skip `buf dep update`.
   - Otherwise (cache miss or TTL expired while online):
     - Coalesce concurrent worker refreshes via `golang.org/x/sync/singleflight` keyed by `(organizationId, workspaceDepsKey)`.
     - Run `buf dep update` with `BUF_CACHE_DIR=<cachePath>/<orgId>`.
     - On success: parse the generated `buf.lock` + `buf dep graph` and upsert into `repository_cached_packages`.
     - On network error when stale cached entries with valid on-disk blobs exist: log a warning, synthesize `buf.lock` from the stale entries, and proceed offline.
     - On network error (or `offlineMode = true`) with missing blobs: fail with an actionable error naming the uncached module(s).

### 3. Checksum-Verified Local-First Plugin Execution (Hash Check A)

- Extend `BufGenPlugin` in `apps/api/pkg/sdkgenerator/buf_resolver.go`:
  - `Local []string` (`yaml:"local,omitempty"`)
  - `ProtocBuiltin string` (`yaml:"protoc_builtin,omitempty"`)
  - `Remote string` (`yaml:"remote,omitempty"`)
  - Internal metadata fields (`LocalBinary string`, `PluginKey string`) not serialized to YAML.
- Add `PluginChecksumManifest` (`apps/api/pkg/sdkgenerator/plugin_checksums.go`):
  - Loads JSON manifest from `sdkGeneration.pluginChecksumsPath` (defaulting to `/usr/local/share/hasir/plugin-checksums.json` when present, or optional embedded/configured path) mapping `<binaryName>` -> `{ "sha256": "<hex>", "version": "..." }`.
  - Computes SHA-256 of the resolved local executable (`exec.LookPath`), memoized by `(path, size, modTime)` so repeated SDK jobs do not re-hash binaries on every run.
  - Resolution policy driven by `sdkGeneration.pluginMode` (`auto` | `local` | `remote`, default `auto`) and `sdkGeneration.offlineMode`:
    - `auto`: If local binary exists **and** its SHA-256 matches the manifest entry -> emit `local:` (or `protoc_builtin:` after verifying `protoc`'s SHA-256). If missing or hash mismatches -> log structured warning (with expected vs actual hash on mismatch) and fall back to `remote:` when `!offlineMode`; fail fast with an actionable error when `offlineMode = true`.
    - `local`: Require verified local binary; never fall back to `remote:`.
    - `remote`: Emit `remote:` (fails if `offlineMode = true`).
- Plugin mapping for all 12 SDKs + documentation:
  - Go: `protoc-gen-go`, `protoc-gen-connect-go`, `protoc-gen-go-grpc`
  - JS/TS: `protoc-gen-es`, `protoc-gen-connect-es`, `protoc-gen-js`
  - Rust: `protoc-gen-prost`, `protoc-gen-tonic`
  - Java: `protoc_builtin: java`, `protoc-gen-grpc-java`
  - C#: `protoc_builtin: csharp`, `protoc-gen-grpc` (symlinked from `grpc_csharp_plugin`)
  - Documentation (`documentation.go`): `protoc-gen-doc` (local-first with checksum verification, fallback to `remote: buf.build/community/pseudomuto-doc`).

### 4. Go Architecture Layers

- **Config (`apps/api/pkg/config/config.go`)**:
  - Extend `SdkGenerationConfig` (all values configurable via `config.json` in dev and `HASIR_SDKGENERATION_*` env vars in prod; zero hardcoded secrets):
    - `CachePath string` (`koanf:"cachePath"`, default `./cache/buf`, env `HASIR_SDKGENERATION_CACHEPATH`)
    - `CacheTtl string` (`koanf:"cacheTtl"`, default `24h`, env `HASIR_SDKGENERATION_CACHETTL`)
    - `PluginMode string` (`koanf:"pluginMode"`, default `auto`, env `HASIR_SDKGENERATION_PLUGINMODE`)
    - `PluginChecksumsPath string` (`koanf:"pluginChecksumsPath"`, env `HASIR_SDKGENERATION_PLUGINCHECKSUMSPATH`)
    - `OfflineMode bool` (`koanf:"offlineMode"`, default `false`, env `HASIR_SDKGENERATION_OFFLINEMODE`)
    - `GoModCachePath string` (`koanf:"goModCachePath"`, env `HASIR_SDKGENERATION_GOMODCACHEPATH`)
    - `NpmCachePath string` (`koanf:"npmCachePath"`, env `HASIR_SDKGENERATION_NPMCACHEPATH`)
- **SDK Generator (`apps/api/pkg/sdkgenerator/`)**:
  - `buf_cache.go`: `BufCacheStore` interface, `CachedModuleRecord`, `buf.lock` v1/v2 parser & synthesizer, `buf dep graph` parser, on-disk blob verifier.
  - `plugin_checksums.go`: `PluginResolver` & `PluginChecksumManifest` (SHA-256 verification + `auto`/`local`/`remote` resolution).
  - `buf_generator.go` & `documentation.go`: Accept cache store, org/repo context, and plugin resolver; wire `BUF_CACHE_DIR` and `BUF_TOKEN` via `EnvRunner`.
- **PostgreSQL Repository (`apps/api/pkg/postgres/registry/`)**:
  - Add cached package CRUD + org-seed lookup methods on `Repository` (`ListCachedPackages`, `UpsertCachedPackage`, `DeleteCachedPackage`, `GetCachedPackageById`, `FindOrgSeedPackage`).
- **Domain Service (`apps/api/internal/registry/`)**:
  - `service_cache.go`: Implements `GetRepositoryCachedPackages`, `CacheRepositoryPackage`, `RefreshRepositoryCachedPackage`, `DeleteRepositoryCachedPackage`.
    - Authorization: `GetRepositoryCachedPackages` verifies repository access (`IsUserMember` / public visibility matching `GetRepository`); mutations verify `authorization.IsUserOwner(ctx, s.orgRepo, repo.OrganizationId, userId)`.
    - `CacheRepositoryPackage` creates a temporary minimal `buf.yaml` with the requested `module_name[:ref]`, runs `buf dep update` + `buf dep graph` into `<cachePath>/<orgId>`, and upserts the resolved lock record idempotently.
    - `DeleteRepositoryCachedPackage` removes the repository row idempotently (returns success if already absent or deletes cleanly; never corrupts sibling repos).
  - `service_sdk_deps.go`: Pass `GOMODCACHE` / `npm_config_cache` when configured; when `offlineMode` is true, skip `npx --yes depcheck` (use pre-installed `depcheck` if on `$PATH`, and pass `--offline` to `npm install`) with bounded context timeout so offline SDK jobs never hang.
- **Transport Handler (`apps/api/internal/registry/handler.go`)**:
  - Wire the 4 new `RegistryService` ConnectRPC handlers delegating to `service`.

### 5. Protobuf Lifecycle & Contract

- **File modified:** `packages/proto/proto/registry/v1/registry.proto`
- **Compatibility:** **Backward-compatible (additive only)**. No existing fields, numbers, types, or RPCs are removed or renamed. Requires `make proto` regeneration only; no `v2` package version is needed.
- **New messages & RPCs on `RegistryService`:**
  - `enum CachedPackageSource { CACHED_PACKAGE_SOURCE_UNSPECIFIED = 0; CACHED_PACKAGE_SOURCE_AUTO = 1; CACHED_PACKAGE_SOURCE_MANUAL = 2; CACHED_PACKAGE_SOURCE_SEEDED = 3; }`
  - `enum CachedPackageStatus { CACHED_PACKAGE_STATUS_UNSPECIFIED = 0; CACHED_PACKAGE_STATUS_CACHED = 1; CACHED_PACKAGE_STATUS_SYNCING = 2; CACHED_PACKAGE_STATUS_FAILED = 3; }`
  - `message CachedPackageDependency { string name = 1; string commit = 2; string digest = 3; }`
  - `message CachedPackage { string id = 1; string repository_id = 2; string module_name = 3; string ref = 4; string commit = 5; string digest = 6; repeated CachedPackageDependency transitive_deps = 7; CachedPackageSource source = 8; CachedPackageStatus status = 9; optional string error_message = 10; google.protobuf.Timestamp last_synced_at = 11; }`
  - `rpc GetRepositoryCachedPackages(GetRepositoryCachedPackagesRequest) returns (GetRepositoryCachedPackagesResponse)` (`idempotency_level = NO_SIDE_EFFECTS`)
  - `rpc CacheRepositoryPackage(CacheRepositoryPackageRequest) returns (CachedPackage)` (`idempotency_level = IDEMPOTENT`)
  - `rpc RefreshRepositoryCachedPackage(RefreshRepositoryCachedPackageRequest) returns (CachedPackage)` (`idempotency_level = IDEMPOTENT`)
  - `rpc DeleteRepositoryCachedPackage(DeleteRepositoryCachedPackageRequest) returns (google.protobuf.Empty)` (`idempotency_level = IDEMPOTENT`)

### 6. Dashboard UI Architecture

- **Design System compliance:** Governed by [DESIGN.md](../../../../DESIGN.md) — specifically **Section 2 (Color Palette & Roles)**, **Section 3 (Typography Rules)**, **Section 4 (Component Stylings: Card, Button, Input, Dialog, AlertDialog, Alert, Empty, Spinner, Sonner)**, and **Section 5 (Layout Principles: Route Structure & Page Layout Patterns)**.
- **Routing (RSC shells + Client content component):**
  - Extend `RepositoryTab` in `apps/dashboard/lib/repository-tabs.ts` with `"cached-packages"`.
  - Add `"Cached Packages"` tab (Lucide `Package` icon) in `RepositoryShell` (`apps/dashboard/components/repository-shell.tsx`).
  - Add RSC route wrappers mirroring `sdk-preferences`:
    - `apps/dashboard/app/(authenticated)/repository/[repositoryId]/cached-packages/page.tsx`
    - `apps/dashboard/app/(authenticated)/repositories/[organizationSlug]/[repositorySlug]/cached-packages/page.tsx`
- **Named UI Components & Sections (`apps/dashboard/components/repository-cached-packages-content.tsx`, `"use client"`):**
  - Uses `useQuery` / `useClient(RegistryService)` from `apps/dashboard/lib/use-client.ts` (never raw `fetch`).
  - **`Cached Packages Header`**: Card header (`card-title` typography) with title "Cached Remote Packages", subtitle describing BSR offline caching, and primary `"Cache Package"` Button (rendered for repository owners; hidden/disabled for non-owners).
  - **`Non-Buf Repository Alert`**: When `repository.managedByBuf` is `false`, displays an `@hasir/ui` `Alert` informing the user that BSR remote package caching applies to Buf-managed repositories, with a link to Repository Settings.
  - **`CachedPackagesTable`**: Lists each `CachedPackage` row with monospace `module_name` (and `ref` badge if set), short `commit` (`font-mono`), `status` badge (`Cached` / `Syncing` / `Failed`), `source` tag (`Auto` / `Manual` / `Seeded`), `last_synced_at` timestamp, expandable transitive dependency count/list, and owner row actions (`Refresh` icon button with `Spinner` while pending, `Remove` destructive button opening `DeleteCachedPackageDialog`). Shows `@hasir/ui` `Empty` state when no packages are cached yet.
  - **`AddCachedPackageDialog`**: `@hasir/ui` `Dialog` with `@hasir/ui` Field + `Input` for BSR module name (e.g. `buf.build/googleapis/googleapis`) and optional ref/tag (e.g. `main`, `v0.10.0`), submitting `CacheRepositoryPackage`, showing Sonner toast feedback and refetching the table.
  - **`DeleteCachedPackageDialog`**: `@hasir/ui` `AlertDialog` confirming removal of the cached package entry from this repository, invoking `DeleteRepositoryCachedPackage` and refetching.

### 7. Dockerfile, Docker Compose & Helm Packaging

- **`apps/api/Dockerfile`**:
  - Switch runtime base from `alpine:3.24` to `debian:bookworm-slim` so prebuilt glibc binaries (`protoc`, `protoc-gen-grpc-java`, `grpc_csharp_plugin`, `protoc-gen-prost`, `protoc-gen-tonic`, Node/JS plugins) run natively without musl compatibility shims.
  - Multi-stage installation pins `buf`, `protoc`, `protoc-gen-go`, `protoc-gen-connect-go`, `protoc-gen-go-grpc`, `protoc-gen-es`, `protoc-gen-connect-es`, `protoc-gen-js`, `protoc-gen-prost`, `protoc-gen-tonic`, `protoc-gen-grpc-java`, `grpc_csharp_plugin` (symlinked as `protoc-gen-grpc`), `protoc-gen-doc`, and `depcheck`, verifies download integrity, and writes `/usr/local/share/hasir/plugin-checksums.json` (SHA-256 of every installed plugin binary + `protoc`).
  - Preserve full offline support on all API release targets (`linux/amd64`, `linux/arm64`, `linux/arm/v7`, `linux/386`, `linux/ppc64le`, `linux/s390x`). Where upstream binaries do not cover the matrix, build from integrity-checked, pinned source in disposable stages. Verify the manifest and offline generation on each target; do not silently omit plugins or reduce the release matrix.
- **Release registration:** Include `deploy/helm/charts/hasir` in the root Bun workspaces so Changesets can version the existing `hasir-helm` package independently of the API and Dashboard. The unversioned `@hasir/helm` wrapper continues to own chart linting.
- **`deploy/docker/docker-compose.yml`**:
  - Add `buf_cache` named volume mounted at `/data/buf-cache` on `hasir-api` and set `HASIR_SDKGENERATION_CACHEPATH: /data/buf-cache`.
- **`deploy/helm/charts/hasir/`**:
  - Add `api.persistence.size.bufCache: 5Gi` in `values.yaml`, corresponding PVC in `templates/api-pvc.yaml`, mount `/data/buf-cache` and set `HASIR_SDKGENERATION_CACHEPATH` in `templates/api-deployment.yaml` / `templates/configmap.yaml`.

## Risks / Trade-offs

- **Docker image size increase**: Bundling `buf`, `protoc`, Node runtime (for `protoc-gen-es`), and all 12 language plugins increases the `hasir-api` image size significantly compared to bare Alpine. Mitigation: use multi-stage builds, copy only required runtime binaries/artifacts, and strip caches/build toolchains from the final stage.
- **Local developer checksum mismatch (`make dev`)**: Developers running `apps/api` outside Docker have host-installed plugin binaries whose SHA-256 differs from the Docker manifest. Mitigation: in `auto` mode, mismatches safely log a warning and fall back to `remote:`; developers wanting offline local dev can point `sdkGeneration.pluginChecksumsPath` at a locally generated manifest.
- **Disk growth in `BUF_CACHE_DIR`**: Repeatedly syncing new BSR commits accumulates immutable blobs on disk. Mitigation: isolate by org, support deleting unreferenced blobs when no repository in the org references a digest, and document PVC sizing in Helm `values.yaml`.
- **BSR `buf.lock` v1 vs v2 differences**: Legacy repositories using `buf.yaml` `version: v1` expect v1 lock syntax (`shake256:` digests). Mitigation: detect workspace version from `buf.yaml` before synthesizing `buf.lock`; if a v1 workspace lacks a compatible v1 digest, fall back cleanly to `buf dep update` when online.

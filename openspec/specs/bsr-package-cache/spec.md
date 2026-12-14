# bsr-package-cache Specification

## Purpose

Cache remote Buf Schema Registry (BSR) modules and verify local code generation plugins so Buf-managed repositories achieve fast cache-hit SDK and documentation builds and complete end-to-end offline generation.

## Requirements

### Requirement: Organization-Isolated Persistent Buf Cache Storage

The system SHALL store downloaded BSR module blobs inside an organization-isolated `BUF_CACHE_DIR` (`<SdkGenerationConfig.CachePath>/<organizationId>`) and persist repository-scoped cache metadata in PostgreSQL (`repository_cached_packages`).

#### Scenario: Unit - Organization cache directory isolation
- **WHEN** `BufCacheStore` resolves the `BUF_CACHE_DIR` path for two repositories belonging to different organizations
- **THEN** each organization receives a distinct directory path scoped by `organizationId`
- **AND** `BUF_CACHE_DIR` is passed only to the subprocess environment without mutating process-global variables

#### Scenario: Integration - Repository deletion cascades cache metadata
- **WHEN** a repository with rows in `repository_cached_packages` is deleted in PostgreSQL
- **THEN** all `repository_cached_packages` rows referencing that `repository_id` are automatically deleted via `ON DELETE CASCADE`
- **AND** cached package rows belonging to sibling repositories remain intact

### Requirement: Digest-Verified Lock Synthesis and Stale-While-Offline Fallback

For Buf-managed repositories without a committed `buf.lock`, the system SHALL synthesize an ephemeral `buf.lock` in the temporary checkout directory when all required BSR modules and transitive dependencies have fresh cached entries whose `b5:` digests exist in `BUF_CACHE_DIR`, and SHALL fall back to stale cached entries when BSR is unreachable.

#### Scenario: Unit - Synthesize buf.lock from fresh cached digests
- **WHEN** `BufCacheStore` resolves dependencies for a `buf.yaml` without a `buf.lock` and all required modules and transitive deps are cached within `SdkGenerationConfig.CacheTtl` with matching on-disk blobs
- **THEN** a valid `buf.lock` containing the direct and transitive `b5:` digests is written into the ephemeral checkout directory
- **AND** `buf dep update` is skipped

#### Scenario: Unit - Digest mismatch falls back to remote BSR when online
- **WHEN** a cached entry's `b5:` digest blob is missing or does not match on disk and `SdkGenerationConfig.OfflineMode` is `false`
- **THEN** lock synthesis is bypassed
- **AND** `buf dep update` runs against remote BSR to re-populate the cache and update the repository's `CachedPackageDTO` metadata

#### Scenario: Integration - Stale cache fallback when BSR is unreachable
- **WHEN** a repository's cached BSR entry exceeds `SdkGenerationConfig.CacheTtl`, `buf dep update` fails with a network error, and the stale entry's `b5:` blob exists on disk
- **THEN** the generator logs a warning and synthesizes `buf.lock` from the stale cached entry
- **AND** SDK generation completes without network access

#### Scenario: Integration - Fail fast in offline mode on uncached dependency
- **WHEN** `SdkGenerationConfig.OfflineMode` is `true` and a repository imports a BSR module whose digest blob is absent from both the repository cache and same-organization sibling caches
- **THEN** SDK generation fails without attempting network calls
- **AND** the error message names the missing BSR module

### Requirement: Same-Organization Offline Blob Seeding for New Repositories

When a newly created Buf-managed repository has no cached entries for a required BSR module, the system SHALL seed the repository's cache metadata from a sibling repository in the same organization whose digest blob exists on disk, while preventing cross-organization seeding.

#### Scenario: Integration - Seed new repository from sibling in same organization
- **WHEN** Repository B is created in Organization X while offline and requires `buf.build/googleapis/googleapis`, which is already cached with status `cached` by Repository A in Organization X
- **THEN** `BufCacheStore` copies the resolved commit, `b5:` digest, and transitive dependencies into `repository_cached_packages` for Repository B with `source = 'seeded'`
- **AND** Repository B synthesizes `buf.lock` and completes SDK generation offline

#### Scenario: Integration - Prevent cross-organization blob seeding
- **WHEN** Repository C in Organization Y requires a BSR module cached only by Repository A in Organization X while offline
- **THEN** `FindOrgSeedPackage` returns no match for Organization Y
- **AND** Repository C does not gain access to Organization X's cached module

### Requirement: Checksum-Verified Local-First Codegen Plugin Execution

The system SHALL verify the SHA-256 hash of local codegen plugin binaries (`protoc-gen-*` and `protoc`) against `PluginChecksumManifest` before emitting `local:` or `protoc_builtin:` entries in `hasir.buf.gen.yaml`, falling back to `remote:` plugins when hashes do not match or binaries are absent online.

#### Scenario: Unit - Local plugin selected when SHA-256 matches manifest
- **WHEN** `PluginResolver` resolves `BufGenPlugin` in `auto` mode and the local binary exists on `$PATH` with a SHA-256 digest matching `PluginChecksumManifest`
- **THEN** the generated `hasir.buf.gen.yaml` emits `local:` (or `protoc_builtin:` for `java`/`csharp`) instead of `remote:`

#### Scenario: Unit - Hash mismatch falls back to remote when online
- **WHEN** `PluginResolver` runs in `auto` mode with `OfflineMode = false` and a local plugin binary's SHA-256 does not match `PluginChecksumManifest`
- **THEN** the resolver logs a checksum mismatch warning
- **AND** `hasir.buf.gen.yaml` emits the plugin's `remote: buf.build/...` entry

#### Scenario: Unit - Hash mismatch or missing binary fails fast offline or in local mode
- **WHEN** `PluginResolver` runs with `PluginMode = "local"` or `OfflineMode = true` and a required local plugin binary is missing or fails SHA-256 verification
- **THEN** generation fails before invoking `buf generate` with an error naming the plugin binary

### Requirement: Offline-Safe Post-Generation Dependency Installation

The system SHALL use configured persistent Go and npm cache paths during post-generation dependency installation and SHALL avoid hanging on remote network downloads when `SdkGenerationConfig.OfflineMode` is enabled.

#### Scenario: Unit - Offline mode avoids remote npx downloads
- **WHEN** `installJsDependencies` runs with `SdkGenerationConfig.OfflineMode = true`
- **THEN** it does not execute `npx --yes depcheck` against the remote npm registry
- **AND** SDK generation still succeeds and commits generated files to the SDK repository

### Requirement: Repository-Scoped BSR Cache Management API

`RegistryService` SHALL expose repository-scoped ConnectRPC endpoints (`GetRepositoryCachedPackages`, `CacheRepositoryPackage`, `RefreshRepositoryCachedPackage`, `DeleteRepositoryCachedPackage`) enforcing organization membership for reads and organization owner role for mutations, with idempotent write semantics.

#### Scenario: Integration - Owner pre-caches and refreshes a BSR module
- **WHEN** an organization owner calls `CacheRepositoryPackage` with a valid repository ID and `module_name = "buf.build/googleapis/googleapis"` while online
- **THEN** the service populates `<CachePath>/<organizationId>`, records the resolved commit, `b5:` digest, and transitive dependencies in `repository_cached_packages` with `source = 'manual'` and `status = 'cached'`, and returns the `CachedPackage`
- **AND** calling `RefreshRepositoryCachedPackage` updates `last_synced_at` and the pinned commit/digest from BSR

#### Scenario: Integration - Non-owner mutation rejected
- **WHEN** a user with `reader` or `author` role calls `CacheRepositoryPackage`, `RefreshRepositoryCachedPackage`, or `DeleteRepositoryCachedPackage`
- **THEN** the handler returns ConnectRPC `CodePermissionDenied`
- **AND** `repository_cached_packages` is unchanged

#### Scenario: E2E - Idempotent CacheRepositoryPackage and DeleteRepositoryCachedPackage
- **WHEN** an organization owner calls `CacheRepositoryPackage` twice with identical `(repository_id, module_name, ref)` inputs
- **THEN** both calls succeed, exactly one row exists in `repository_cached_packages` for that tuple, and the persisted state is identical after both calls
- **AND** calling `DeleteRepositoryCachedPackage` twice with the same package ID succeeds idempotently without corrupting state or sibling repositories

#### Scenario: E2E - Push-to-SDK generation succeeds end-to-end offline after pre-caching
- **WHEN** an organization owner pre-caches `buf.build/bufbuild/protovalidate` via `CacheRepositoryPackage`, disconnects BSR network access (`OfflineMode = true`), and pushes a `.proto` commit importing `buf/validate/validate.proto` over Git-SSH to a Buf-managed repository in the same organization
- **THEN** the queued SDK generation job synthesizes `buf.lock`, executes checksum-verified local plugins, generates the SDK and documentation offline, and publishes the commit-pinned SDK repository

### Requirement: Dashboard Cached Packages Management Interface

The Dashboard SHALL expose a `Cached Packages` tab (`RepositoryTab = "cached-packages"`) in `RepositoryShell` rendered by `RepositoryCachedPackagesContent` as defined in `design.md` Section 6 (Dashboard UI Architecture).

#### Scenario: Unit - CachedPackagesTable renders cached entries and owner controls
- **WHEN** `RepositoryCachedPackagesContent` receives a list of `CachedPackage` entries for a Buf-managed repository viewed by an organization owner
- **THEN** `Cached Packages Header` displays the `"Cache Package"` button
- **AND** `CachedPackagesTable` renders each entry's `module_name`, `ref`, short `commit`, `status` badge, `source` tag, `last_synced_at`, transitive dependency count, and `Refresh` / `Remove` actions

#### Scenario: Unit - Non-Buf repository displays informational alert
- **WHEN** `RepositoryCachedPackagesContent` renders for a repository where `managedByBuf` is `false`
- **THEN** `Non-Buf Repository Alert` is displayed informing the user that BSR remote package caching applies to Buf-managed repositories

#### Scenario: E2E - Owner adds and removes a cached package from the Dashboard
- **WHEN** an organization owner opens `AddCachedPackageDialog`, submits a BSR module name, and subsequently confirms removal in `DeleteCachedPackageDialog`
- **THEN** the Dashboard calls `CacheRepositoryPackage` via `useClient(RegistryService)` and displays the new row in `CachedPackagesTable`
- **AND** confirming `DeleteCachedPackageDialog` calls `DeleteRepositoryCachedPackage` and removes the row with Sonner toast feedback

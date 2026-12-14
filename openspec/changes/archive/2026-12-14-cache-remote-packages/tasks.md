# Tasks

## 1. Database Schema & Migration (`apps/api`)

- [x] 1.1 Create raw SQL migration pair `apps/api/migrations/000022_create_repository_cached_packages_table.{up,down}.sql` defining `repository_cached_packages` with unique `(repository_id, module_name, ref)`, `ON DELETE CASCADE`, check constraints, and indexes.
  - **Verify:** Both `.up.sql` and `.down.sql` exist and parse cleanly against PostgreSQL.
- [x] 1.2 Update `apps/api/migrations_test.go` to register the new migration pair (bump expected version to `22`, verify columns, constraints, indexes, cascade delete, and clean rollback).
  - **Verify:** `cd apps/api && go test -count=1 ./... -run TestMigrations` passes.

## 2. Protobuf Contract (`packages/proto`)

- [x] 2.1 Add `CachedPackageSource`, `CachedPackageStatus`, `CachedPackageDependency`, `CachedPackage`, request/response messages with protovalidate constraints, and the 4 `RegistryService` RPCs (`GetRepositoryCachedPackages`, `CacheRepositoryPackage`, `RefreshRepositoryCachedPackage`, `DeleteRepositoryCachedPackage`) to `packages/proto/proto/registry/v1/registry.proto`.
  - **Verify:** Schema diff is purely additive with no removed/renamed fields or reused field numbers.
- [x] 2.2 Run `make proto` and verify `buf lint` and breaking checks pass.
  - **Verify:** `make proto && cd packages/proto && buf lint && buf breaking --against .git#branch=main` exits 0 with zero warnings.

## 3. Configuration & SDK Generator Caching Core (`apps/api`)

- [x] 3.1 Extend `SdkGenerationConfig` in `apps/api/pkg/config/config.go` with `CachePath`, `CacheTtl`, `PluginMode`, `PluginChecksumsPath`, `OfflineMode`, `GoModCachePath`, and `NpmCachePath` plus getters and unit tests in `apps/api/pkg/config/config_test.go`.
  - **Verify:** `cd apps/api && go test -count=1 ./pkg/config/...` passes.
- [x] 3.2 Add environment-aware command execution (`EnvRunner` / `WithEnv`) to `apps/api/pkg/sdkgenerator/runner.go` and update mocks (`cd apps/api && make generate-mocks`) so `BUF_CACHE_DIR`, `BUF_TOKEN`, `GOMODCACHE`, and `npm_config_cache` are passed per subprocess without mutating process-global env.
  - **Verify:** `cd apps/api && go test -count=1 ./pkg/sdkgenerator/... -run TestCommandRunner` passes.
- [x] 3.3 Implement `apps/api/pkg/sdkgenerator/plugin_checksums.go` (`PluginChecksumManifest` + `PluginResolver`) and extend `BufGenPlugin` in `buf_resolver.go` and all 12 `buf_*_generators.go` + `documentation.go` with local plugin / `protoc_builtin` definitions and SHA-256 verification (`auto` local-first with remote fallback, strict `local`, and `remote` modes).
  - **Verify:** Unit tests cover matching hash -> `local:`/`protoc_builtin:`, mismatched hash -> warning + `remote:` online, and fail-fast in `local`/`OfflineMode`; `cd apps/api && go test -count=1 ./pkg/sdkgenerator/...` passes.
- [x] 3.4 Implement `apps/api/pkg/sdkgenerator/buf_cache.go` (`BufCacheStore` interface, org-isolated `BUF_CACHE_DIR` path resolution, `buf.lock` v1/v2 parsing & synthesis, `buf dep graph` parsing, on-disk `b5:` digest verification, `singleflight` coalescing) and integrate it into `buf_generator.go` and `documentation.go` without mutating repository `buf.yaml` or `buf.gen.yaml`.
  - **Verify:** Unit tests cover fresh synthesis (skipping `buf dep update`), digest mismatch fallback, stale-while-offline fallback, fail-fast uncached offline error, and byte-for-byte unchanged `buf.yaml`; `cd apps/api && go test -count=1 ./pkg/sdkgenerator/...` passes.

## 4. PostgreSQL Repository, Registry Service & ConnectRPC Transport (`apps/api`)

- [x] 4.1 Implement `CachedPackageDTO` and PostgreSQL persistence methods (`ListCachedPackages`, `UpsertCachedPackage`, `DeleteCachedPackage`, `GetCachedPackageById`, `FindOrgSeedPackage`) in `apps/api/internal/registry/` and `apps/api/pkg/postgres/registry/`, then regenerate Go mocks (`cd apps/api && make generate-mocks`).
  - **Verify:** `cd apps/api && go test -count=1 ./pkg/postgres/registry/...` passes with real testcontainers Postgres, including same-org seeding and cross-org isolation assertions.
- [x] 4.2 Implement `apps/api/internal/registry/service_cache.go` (`GetRepositoryCachedPackages`, `CacheRepositoryPackage`, `RefreshRepositoryCachedPackage`, `DeleteRepositoryCachedPackage`), wire `BufCacheStore` and `PluginResolver` into `NewService` (`service.go`) and `GenerateSDK` / `GenerateDocumentation` (`service_sdk.go`), and update `service_sdk_deps.go` for persistent Go/npm caches and offline-safe JS dependency handling.
  - **Verify:** `cd apps/api && go test -count=1 ./internal/registry/...` passes, covering owner/member authorization, org-level seeding, offline generation, and non-blocking offline JS dep handling.
- [x] 4.3 Register the 4 new ConnectRPC handlers in `apps/api/internal/registry/handler.go` and add handler unit tests in `apps/api/internal/registry/handler_test.go`.
  - **Verify:** `cd apps/api && go test -count=1 ./internal/registry/... -run TestHandler` passes.
- [x] 4.4 Write idempotency tests: call `CacheRepositoryPackage`, `RefreshRepositoryCachedPackage`, and `DeleteRepositoryCachedPackage` twice with identical inputs against a test database, asserting identical final state and zero state corruption after both calls.
  - **Verify:** `cd apps/api && go test -count=1 ./... -run Idempotency` passes.
- [x] 4.5 Write end-to-end offline push-to-SDK integration test verifying pre-caching a BSR module, enabling `OfflineMode = true`, and generating an SDK + docs for a newly created repository in the same organization using synthesized `buf.lock` and checksum-verified local plugins.
  - **Verify:** `cd apps/api && go test -count=1 ./internal/registry/... -run TestOfflineSdkGeneration` passes.

## 5. Container & Deployment Packaging (`apps/api`, `deploy`)

- [x] 5.1 Update `apps/api/Dockerfile` to use `debian:bookworm-slim` runtime stage with multi-stage installation of pinned `buf`, `protoc`, `protoc-gen-*` plugins invoked by our generators, and `depcheck`, generating `/usr/local/share/hasir/plugin-checksums.json` at build time.
  - **Verify:** `docker build -f apps/api/Dockerfile .` succeeds and `/usr/local/share/hasir/plugin-checksums.json` contains valid SHA-256 entries matching every installed binary.
- [x] 5.2 Add persistent `buf_cache` volume and `HASIR_SDKGENERATION_CACHEPATH=/data/buf-cache` configuration to `deploy/docker/docker-compose.yml` and `deploy/helm/charts/hasir/` (`values.yaml`, `templates/api-pvc.yaml`, `templates/api-deployment.yaml`, `templates/configmap.yaml`).
  - **Verify:** `helm template hasir deploy/helm/charts/hasir` renders valid manifests with the new PVC and env var, and `docker compose -f deploy/docker/docker-compose.yml config` exits 0.

## 6. Dashboard UI (`apps/dashboard`)

- [x] 6.1 Extend `RepositoryTab` in `apps/dashboard/lib/repository-tabs.ts` and add the `"Cached Packages"` tab to `RepositoryShell` (`apps/dashboard/components/repository-shell.tsx`), plus RSC route pages at `apps/dashboard/app/(authenticated)/repository/[repositoryId]/cached-packages/page.tsx` and `apps/dashboard/app/(authenticated)/repositories/[organizationSlug]/[repositorySlug]/cached-packages/page.tsx`.
  - **Verify:** `bunx turbo run typecheck --filter=hasir-dashboard` exits 0.
- [x] 6.2 Implement `apps/dashboard/components/repository-cached-packages-content.tsx` (`Cached Packages Header`, `Non-Buf Repository Alert`, `CachedPackagesTable`, `AddCachedPackageDialog`, `DeleteCachedPackageDialog`) using `useClient(RegistryService)` / `useQuery` and `@hasir/ui` primitives per `DESIGN.md` Sections 2-5.
  - **Verify:** `bunx eslint apps/dashboard/components/repository-cached-packages-content.tsx && bunx turbo run typecheck --filter=hasir-dashboard` exits 0.
- [x] 6.3 Add unit/component tests for `RepositoryCachedPackagesContent` and `repositoryTabFromPath` covering table rendering, owner vs. non-owner actions, non-Buf repository alert, add/refresh/remove flows, and empty state.
  - **Verify:** `cd apps/dashboard && bun test` passes.

## 7. Verification, Security & Release Gates

- [x] 7.1 Verify test coverage >=85% for all changed Go and TypeScript packages.
  - **Verify:** `cd apps/api && go test -cover ./pkg/config/... ./pkg/sdkgenerator/... ./pkg/postgres/registry/... ./internal/registry/...` and `cd apps/dashboard && bun test --coverage` each report >=85% coverage on changed packages.
- [x] 7.2 Run full lint, typecheck, test, and knowledge graph update gates.
  - **Verify:** `make lint && make typecheck && make test` exits 0 with zero errors or warnings; run `graphify update .`.
- [x] 7.3 Run `make vuln` and grep changed files for hardcoded secrets (tokens, keys, passwords, connection strings with embedded credentials).
  - **Verify:** `make vuln` exits 0 with zero high/critical vulnerabilities and secret grep finds no hits.
- [x] 7.4 Run `bun changeset` to create a changeset entry for affected app(s) (`hasir-api`, `hasir-dashboard`, `hasir-helm`).
  - **Verify:** A new changeset file appears under `.changeset/` and no `package.json` versions were manually bumped.

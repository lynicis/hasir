# Tasks

## 1. PostgreSQL Migration

- [x] 1.1 Add `000021_add_resource_slugs.{up,down}.sql` using the allocation, backfill, and uniqueness rules in design.md. Update `apps/api/migrations_test.go` for the new pair, latest version, and post-migration insert fixtures. Verify `cd apps/api && go test -count=1 . -run TestMigrations` checks backfill collisions, tombstones, unchanged UUIDs/paths, and the new step down/up.

## 2. Protobuf Metadata

- [x] 2.1 Add response fields to `Organization` and `Repository` without modifying existing fields, requests, or RPC declarations. Run `make proto` from the root; verify `buf lint` passes with zero warnings and `buf breaking --against "$(git rev-parse --path-format=absolute --git-common-dir)#branch=main,subdir=packages/proto"` passes from `packages/proto`. Verify generated files are not tracked for this change.
- [x] 2.2 Generate protobuf bindings before affected CI lint, test and build commands and before app image builds in release, container security scan and local Docker workflows. Verify the workflows with `actionlint` and exercise generation and the app build paths from a clean snapshot without relying on checked-in bindings. Do not commit `packages/proto/gen/` changes.

## 3. API Persistence and Services

- [x] 3.1 Implement Go slug-base normalization and organization insert allocation, leaving the slug untouched on updates. Verify with unit fixtures shared with the SQL expectations and `cd apps/api && go test -count=1 ./internal/organization/... ./pkg/postgres/organization/...` for scoped uniqueness, concurrent creation and organization tombstones.
- [x] 3.2 Implement repository slug allocation at insert, preserving UUID-based storage and rollback on failure. Verify `cd apps/api && go test -count=1 ./internal/registry/... ./pkg/postgres/registry/...` covers same-name repos across tenants, concurrent collisions within a tenant, and unchanged paths.
- [x] 3.3 Add active organization and scoped active repository lookup by slug. Regenerate changed Go interface mocks with `cd apps/api && make generate-mocks`; verify lookup tests reject wrong-parent, deleted-resource, and deleted-parent lookups.
- [x] 3.4 Populate slug metadata for organization and repository detail, list and search projections; keep search ordering, membership filters, pagination, and existing UUID fields unchanged. Verify with `cd apps/api && go test -count=1 ./internal/organization/... ./internal/registry/... ./pkg/postgres/organization/... ./pkg/postgres/registry/...`, including multi-tenant search results and list/detail projections.
- [x] 3.5 Write idempotency tests: call organization and repository assignment twice for the same UUID and assert unchanged slug, row count and storage after both calls. Repeat `UpdateOrganization` and `UpdateRepository` with identical inputs and the same idempotency key; assert current duplicate status and identical persisted state after both calls. Verify in the affected Go packages against PostgreSQL.

## 4. API Transports

- [x] 4.1 Wire the two bearer-authenticated Dashboard resolver paths in `main.go`. Verify HTTP handler tests cover member success, missing/expired token denial, and identical 404 responses for missing, wrong-parent, deleted and non-member addresses.
- [x] 4.2 Add the shared legacy/readable Git address parser and resolver, including strict pair validation. Verify parser tests cover optional legacy `.git`, the required readable `.git`, operation separation, and rejecting malformed paths without invoking storage or Git.
- [x] 4.3 Wire HTTP Git service discovery and upload/receive operations to the resolved UUID-based path without changing authentication, streaming or authorization. Verify `cd apps/api && go test -count=1 ./internal/registry/...` covers both remote forms and the same authorization and storage target for discovery, fetch and push.
- [x] 4.4 Wire SSH Git commands to the same resolver, preserving SDK command dispatch and UUID-based ref locking. Use the CommandRunner streaming boundary for changed Git execution wiring. Verify `cd apps/api && go test -count=1 ./internal/registry/... ./pkg/sdkgenerator/...` covers readable and legacy paths, failed lookup without execution, and write authorization and post-push identity.
- [x] 4.5 Add real Git HTTP and SSH transport tests using a disposable bare repo. Write idempotency tests: push an identical ref update via readable and UUID aliases on each transport; assert the same UUID-based Git state after both pushes. Verify clone/fetch equality, denied reader pushes, denied non-member fetches, and SDK trigger UUID/commit using the same fixtures.

## 5. Dashboard

- [x] 5.1 Make the organization server route resolve slugs using the session bearer while retaining the UUID route and existing client pages. Verify direct entry and reload for every organization tab and confirm organization data and mutations still send UUIDs.
- [x] 5.2 Add the readable repository route wrappers and share the existing client detail shell and tab pages with UUID routes. Verify both route families load the same data and active tab, including a repository slug equal to a tab name; exercise settings, files, SDK links, and generated docs with resolved UUIDs.
- [x] 5.3 Update Dashboard cards, `SearchDropdown`, repository rows, and detail navigation to emit canonical paths with UUID fallback for missing metadata. Verify `cd apps/dashboard && bun test components/dashboard.test.tsx components/search-dropdown.test.tsx components/repository-item.test.tsx` and verify same-resource navigation after a rename.
- [x] 5.4 Update `CloneUrls` and the SSH setup example. Verify `cd apps/dashboard && bun test components/clone-urls.test.tsx` covers both protocols, copy text, and UUID fallback when slug metadata is absent.

## 6. Integration and Release

- [x] 6.1 Exercise the real Dashboard with the migrated API: navigate via cards and search, reload readable detail tabs, open old UUID bookmarks, rename resources, and confirm a non-member cannot resolve the paths. Verify the Dashboard's copied URLs also work in the Git transport tests on the same fixture.
- [ ] 6.2 Verify test coverage >=85% for changed packages: run `cd apps/api && go test -cover ./...` and `cd apps/dashboard && bun test --coverage`; confirm each changed package/workspace meets the threshold.
- [x] 6.3 Verify build, lint and typecheck with `make build`, `make lint`, `make typecheck`, and `make test`; run `bun prettier --check` on the changed TypeScript files. Run `graphify update .` after code edits and verify the graph update succeeds.
- [ ] 6.4 Run `make vuln` and grep changed files for hardcoded secrets (tokens, keys, passwords, connection strings with embedded credentials). Verify zero high/critical vulnerabilities and no hardcoded secrets; document any medium findings.
- [x] 6.5 Run `make release` to create a changeset entry for the affected API and Dashboard apps. Verify the new `.changeset/` entry covers both apps without manually changing package versions.

# Spec Delta: Protobuf Pipeline

## MODIFIED Requirements

### Requirement: SDK Generation Honors Repository Buf Workspace

SDK and documentation generation SHALL run buf in the repository's own buf workspace, SHALL NOT rewrite an existing `buf.yaml` or `buf.gen.yaml`, and MAY synthesize an ephemeral `buf.lock` in the temporary checkout when the workspace lacks a committed `buf.lock` and all dependencies are satisfied by verified local BSR cache entries.

#### Scenario: Monorepo with nested buf workspace

- **WHEN** a pushed commit has no root buf config and exactly one `buf.yaml` outside `.`-prefixed, `node_modules`, and `vendor` dirs
- **THEN** buf commands run in that directory
- **AND** the existing `buf.yaml` is byte-for-byte unchanged

#### Scenario: Locked dependencies

- **WHEN** the workspace ships its own buf config and `buf.lock`
- **THEN** `buf dep update` is not run
- **AND** `buf generate` resolves locked `b5:` digests from the organization's `BUF_CACHE_DIR` when present

#### Scenario: Unlocked workspace satisfied by local BSR cache

- **WHEN** the workspace ships its own `buf.yaml` without a committed `buf.lock` and all declared dependencies have verified entries in `BufCacheStore` and `BUF_CACHE_DIR`
- **THEN** an ephemeral `buf.lock` is synthesized in the temporary checkout directory and `buf dep update` is not run
- **AND** the existing `buf.yaml` and `buf.gen.yaml` remain byte-for-byte unchanged

#### Scenario: Ambiguous workspaces

- **WHEN** two or more sibling buf workspaces exist and no root config
- **THEN** generation fails with an error listing each workspace path

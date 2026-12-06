# resource-addressing Specification

## Purpose
Give organizations and repositories stable, recognizable addresses in Hasir while preserving existing UUID-based references and access controls.

## Requirements

### Requirement: Stable name-derived slugs

Each organization and repository SHALL have a stable lowercase URL slug derived from its display name at assignment. Organization slugs SHALL be globally unique; repository slugs SHALL be unique within their organization. Renames SHALL NOT change an assigned slug, and a soft-deleted resource's slug SHALL NOT be reassigned within its scope.

#### Scenario: Unit — normalize a display name
- **WHEN** the slug base is derived for ` Payments & Billing `
- **THEN** the base is `payments-billing`
- **AND** no whitespace or punctuation from the display name is retained except single hyphen separators.

#### Scenario: Unit — produce valid bases for edge-case names
- **WHEN** a name has no ASCII letters or digits, is overlong, or normalizes to a UUID-shaped string
- **THEN** the slug base is respectively the resource-kind fallback, a bounded nonempty base, or a kind-prefixed base that cannot be mistaken for a UUID.

#### Scenario: Integration — backfill collisions without moving data
- **WHEN** a database with `Payments` and `PAYMENTS` in one organization and `Payments` in a second organization is upgraded
- **THEN** the first organization's two rows get `payments` and `payments--2` in earliest-created order with UUID as the tiebreaker, and the second organization's row gets `payments`
- **AND** the same rule applies globally for organizations and does not change any UUID, relationship, or stored Git path.

#### Scenario: Integration — simultaneous creates get distinct addresses
- **WHEN** two independent creates in the same slug scope produce the same base and race to persist
- **THEN** each accepted create has one distinct slug and no row or storage path is overwritten.

#### Scenario: Integration — retry assignment for the same UUID
- **WHEN** assignment for a newly created organization or repository is repeated with the same resource UUID and inputs
- **THEN** the resource keeps its original slug and no second slug, row, or bare repository is created for that UUID
- **AND** this does not turn two independent unkeyed RPC create requests into one operation.

#### Scenario: Integration — rename replay preserves the assigned address
- **WHEN** a member authorized to edit an organization or repository changes its display name and repeats the identical update with the same idempotency key
- **THEN** the display name is the requested value and the same UUID and slug remain assigned after both requests
- **AND** the duplicate request follows the existing RPC idempotency response contract.

#### Scenario: Integration — deleted address stays reserved
- **WHEN** an organization or repository is soft-deleted and another is created in that slug scope with the same display name
- **THEN** the new resource gets a different slug and the deleted address does not resolve to the new resource.

### Requirement: Readable dashboard navigation

The dashboard SHALL emit readable organization and repository links and retain existing UUID bookmarks and tab behavior. Readable paths SHALL resolve to UUIDs for resource operations without bypassing authorization. UI behavior follows design.md → **Dashboard Navigation and Clone URLs**.

#### Scenario: E2E — readable links and direct navigation reach the same resource
- **WHEN** an authorized member follows an organization or repository link from dashboard cards, search results, or an organization repository row, or directly loads the same address
- **THEN** it opens `/organization/acme` or `/repositories/acme/payments` and the existing default tab appears
- **AND** navigating to or reloading a nested tab keeps the readable base and uses the same UUID-backed data and permission-gated actions.

#### Scenario: E2E — old bookmarks and client identity continue working
- **WHEN** an authorized member loads an existing UUID detail or nested-tab URL
- **THEN** it still displays the same organization or repository and tab
- **AND** existing list, search and detail RPCs continue returning UUIDs in existing ID fields, with slugs as additive response metadata only.

#### Scenario: E2E — inaccessible readable addresses do not disclose resources
- **WHEN** a signed-in user without membership loads a readable URL for a private organization or repository, or supplies a repository slug under the wrong organization
- **THEN** no resource content or UUID is disclosed by the address lookup and it responds as for an unknown address.

### Requirement: Readable Git remotes

Hasir SHALL accept HTTPS and SSH Git remotes addressed by organization and repository slug and continue accepting UUID remotes. Both SHALL use the same stored repository and access rules. The dashboard SHALL offer readable clone URLs per design.md → **Dashboard Navigation and Clone URLs**.

#### Scenario: E2E — copy and clone on both transports
- **WHEN** a member uses either clone URL shown for `acme/payments`
- **THEN** HTTPS uses `/git/acme/payments.git` and SSH uses `/acme/payments.git`
- **AND** Git clone or fetch returns the same refs and commit as the existing UUID remote on that transport, including after a display-name edit.

#### Scenario: E2E — repeat the same push across aliases
- **WHEN** an authorized writer pushes a commit through the readable remote and repeats the identical ref update through the UUID remote, on HTTPS or SSH
- **THEN** the second push leaves the target refs and commit history unchanged and no other repository changes
- **AND** any generation triggered by the update is attributed to the same repository UUID and commit as for a legacy push.

#### Scenario: E2E — read and write permissions match across aliases
- **WHEN** a reader attempts a push or a non-member attempts to fetch a private repository through either HTTPS or SSH
- **THEN** the readable and UUID remote both deny that operation without changing refs.

#### Scenario: Unit — reject invalid address shapes before Git execution
- **WHEN** the Git address parser receives a malformed readable pair, an unsupported path shape, or a Git endpoint token in place of a repository address
- **THEN** the invalid target is rejected before it can select a repository or become a filesystem path.

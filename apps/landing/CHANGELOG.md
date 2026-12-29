# hasir-landing

## 1.2.3

### Patch Changes

- Updated dependencies [77bc3e9]
  - @hasir/ui@0.0.1

## 1.2.2

### Patch Changes

- 346d917: Redesign the landing page around a Git push with switchable SDK and API documentation examples and self-hosting guides.

## 1.2.1

### Patch Changes

- 1637c43: Pin transitive `cross-spawn`, `ws`, `terser` and `minimatch` to patched releases via root overrides so `bun audit` (and the CodeQL Go job that shells out to `make vuln`) no longer fails on known advisories.

## 1.2.0

### Minor Changes

- 4910475: - **hasir-api**: Discover repository Buf workspaces while preserving existing configs, harden documentation reads with `os.OpenRoot`, refactor registry/SSH/job-queue internals, update Go builder image to `golang:1.27-alpine`, and refresh dependencies.
  - **hasir-dashboard**: Share Connect transport across providers, refactor key panel and repository views, fix profile layout and test setup, and update Dockerfile workspace handling.
  - **hasir-landing**: Migrate to vinext on Cloudflare Workers and redesign landing page layout and design tokens.

## 1.1.0

### Minor Changes

- 49d477b: New minor release

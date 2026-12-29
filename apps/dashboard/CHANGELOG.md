# hasir-dashboard

## 1.5.2

### Patch Changes

- Updated dependencies [77bc3e9]
  - @hasir/ui@0.0.1

## 1.5.1

### Patch Changes

- ddb7783: Show organization settings beside the repository list, with a compact organization picker and header on phones.
- Update dashboard dependencies (Connect, OpenTelemetry, React Query, Framer Motion, Lucide, React Hook Form, Zustand, and dev tooling) and align Next.js with the workspace override.

## 1.5.0

### Minor Changes

- 02e85ac: Cache verified Buf Schema Registry modules within each organization so repositories can generate SDKs and documentation offline using local plugins. Manage cached packages in the Dashboard and configure persistent cache storage in Helm.

### Patch Changes

- 1637c43: Pin transitive `cross-spawn`, `ws`, `terser` and `minimatch` to patched releases via root overrides so `bun audit` (and the CodeQL Go job that shells out to `make vuln`) no longer fails on known advisories.

## 1.4.2

### Patch Changes

- 181d100: Stable readable organization and repository addresses across dashboard links, routes, Git remotes and API responses, with UUID compatibility. Also fixes SDK documentation generation and dependency installs, treats SDK preferences as the source of truth when generating, and lets the dashboard save explicit SDK preferences on Buf repositories.

## 1.4.1

### Patch Changes

- 4910475: - **hasir-api**: Discover repository Buf workspaces while preserving existing configs, harden documentation reads with `os.OpenRoot`, refactor registry/SSH/job-queue internals, update Go builder image to `golang:1.27-alpine`, and refresh dependencies.
  - **hasir-dashboard**: Share Connect transport across providers, refactor key panel and repository views, fix profile layout and test setup, and update Dockerfile workspace handling.
  - **hasir-landing**: Migrate to vinext on Cloudflare Workers and redesign landing page layout and design tokens.

## 1.3.0

### Minor Changes

- 49d477b: New minor release

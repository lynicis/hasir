# Landing workflow implementation plan

**Goal:** Explain one Git push with working SDK, docs and setup examples.
**Architecture:** Use the existing Vinext page, React components and the shared landing-only CSS entry. No new dependencies.
**Spec:** design.md, Registry workflow.

## Review focus

Mobile overflow, navigation targets, keyboard operation, clipboard denial and stale copy feedback after switching output.

## 1. Page and output explorer

- [x] Replace the banner and counter in `apps/landing/{app,components}` with the illustrated hero and combined workflow and language explorer. Verify the example shows the same schema in each output and no push-time validation claim.
- [x] Update deployment, features and footer, and replace `packages/ui/src/styles/landing.css`. Verify all hash links, responsive layouts, both setup paths, copy success, failure and reset in a browser.

## 2. Verification

- [x] Run landing lint, typecheck and build. Verify all exit successfully.
- [x] Verify test coverage >=85% for changed packages (`bun test --coverage`).
- [x] Run `make vuln` and grep changed files for hardcoded secrets; verify no findings.
- [x] Run `bun changeset` to create a changeset entry for affected app(s); verify a new file under `.changeset/`.

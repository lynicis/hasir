# Dashboard Sidebar Implementation Plan

**Goal:** Make organization switching and repository ownership clear on `/dashboard`.

**Architecture:** Keep the existing Dashboard client queries. Render one organization list in either the sidebar or a mobile popover. Keep header actions accessible at narrow widths.

**Tech stack:** Next.js, React, Tailwind, @hasir/ui, Bun.

**Spec:** [Selected layout B](design.md)

## Global constraints

Keep pagination independent, preserve route helpers and avoid new dependencies or API calls.

## Review focus

Long names must wrap, missing slugs must retain ID links, paging organizations must not clear the active filter, keyboard selection must close the mobile menu, and errors must not masquerade as empty results.

## Dashboard

- [x] Update `apps/dashboard/components/dashboard.test.tsx` for organization context, active filter, errors and page counts. Verify readable and fallback repository links.
- [x] Apply layout B to `apps/dashboard/components/dashboard.tsx` and adapt `header.tsx` spacing for phones. Check responsive behavior, long names, keyboard selection and both themes in Chromium.
- [ ] Verify test coverage >=85% for changed packages. Focused `bun test --coverage` passed the threshold for both changed components, not a measurement of the full package.
- [x] Run `make vuln` and grep changed files for hardcoded secrets (tokens, keys, passwords, connection strings with embedded credentials). Expect no findings.
- [x] Run `bun changeset` to create a changeset entry for affected app(s); verify a dashboard patch entry under `.changeset/`.

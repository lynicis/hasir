## Why

Engineers need to see what Hasir produces from a Git push before picking a deployment method. The current page repeats the pipeline and incorrectly promises push-time breaking-change rejection.

## What Changes

Show a single commit, generated SDKs and documentation, and accurate setup entry points. Affects apps/landing and the landing stylesheet in packages/ui only.

## Implementation Branch

`redesign-landing`

## Non-goals

No backend or dashboard changes, PostgreSQL migration, protobuf changes, new variables or secrets. No live registry or deployment from the page.

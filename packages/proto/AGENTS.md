# Proto Package Instructions (`packages/proto`)

## Commands
| Task | Command |
|------|---------|
| Generate Go & TS code (`gen/`) | `make proto` (from repo root) |
| Lint schemas | `bunx buf lint` |
| Check breaking changes vs `main` | `bunx buf breaking --against '../../.git#branch=main,subdir=packages/proto'` |

## Code Map
| Path | Purpose |
|------|---------|
| `proto/{user,organization,registry}/v1/*.proto`, `proto/shared/*.proto` | Protobuf schema definitions |
| `buf.yaml`, `buf.gen.yaml` | Buf workspace, lint/breaking rules, and codegen targets |
| `gen/{go,js}/` | Generated Go and TS SDKs (regenerate via `make proto`; never edit by hand) |

## Key Conventions
- Import other schemas relative to `proto/` (e.g. `shared/filter.proto`), matching `buf.yaml` module root `proto/`.
- Publish schema releases to the Buf Schema Registry via `proto/v*` tags (`proto-release.yml`), independent of app and Helm tags.

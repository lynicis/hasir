# Landing Site Instructions (`apps/landing`)

## Commands
| Task | Command |
|------|---------|
| Start local dev server (`:3001`) | `bun run dev` |
| Build Cloudflare Worker bundle | `bun run build` |
| Preview built Worker locally | `bun run start` |
| Lint single file | `bunx eslint components/hero.tsx` |
| Typecheck workspace | `bun run typecheck` |

## Code Map
| Area | Location |
|------|----------|
| App Router entrypoints & metadata | `app/{layout,page}.tsx`, `app/{robots,sitemap}.ts` |
| Landing sections | `components/` |
| Vite + Vinext + Cloudflare config | `vite.config.ts`, `cloudflare.config.ts` |

## Key Conventions
- Built with `vinext` + Vite + Cloudflare Workers (`cf` CLI + `@cloudflare/vite-plugin` v2), not a standard Next.js server.
- Auto-deploys to Cloudflare Workers on pushes to `main` touching `apps/landing/**` or `packages/ui/**` (`.github/workflows/deploy-landing.yml`); do not run `bun run deploy` unless asked.

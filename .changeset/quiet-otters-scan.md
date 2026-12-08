---
"hasir-dashboard": patch
"hasir-landing": patch
---

Pin transitive `cross-spawn`, `ws`, `terser` and `minimatch` to patched releases via root overrides so `bun audit` (and the CodeQL Go job that shells out to `make vuln`) no longer fails on known advisories.

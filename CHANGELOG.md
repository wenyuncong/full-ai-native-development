# Changelog

All notable changes are documented in this file.

## [Unreleased] — Open Core split

- **Build-tag decoupling**: commercial layer (`saas/`, `auth/saas.go`,
  `bridges/standalone-saas/`, `cmd/kernel-gateway/saas_api.go`,
  `platform_api.go`, `commercial_saas.go`) is now gated behind
  `//go:build saas`. Default `go build ./...` is a pure Apache-2.0
  Open Core binary.
- **Neutral hook surface**: `cmd/kernel-gateway/commercial.go` (build-tag-free)
  declares the commercial hook shape; `commercial_saas.go` (real) and
  `commercial_oss.go` (no-op) are the two implementations. `main.go` no
  longer imports `saas` or `standalonesaas` directly.
- **SPA embed split (`spa_embed` tag)**: `console-spa/embed.go` now ships a
  tiny in-memory placeholder by default so `go build ./...` works on a
  fresh checkout with no `npm run build`. The real `//go:embed dist`
  moved to `embed_spa.go` (`//go:build spa_embed`); combine with `-tags
  "saas spa_embed"` to ship a binary with the real UI embedded.
- **Self-contained test fixture**: `setMethodologyRoot` no longer defaults
  to `G:\企业级梦境系统`. It builds a deterministic git methodology source
  in `t.TempDir()` (AGENTS.md, rules, SKILL_MANIFEST, one skill,
  `git init`+commit) so the suite runs cleanly on any machine.
- **sync-open-source.ps1 hardening**: robocopy uses `/XJ` to skip
  junctions; `dist/`/`node_modules/`/`bin/`/`data/`/`temp/` are now
  excluded by leaf name at any depth (not just repo root); the leak scan
  additionally fails on any `node_modules/` or `dist/` directory and any
  private frontend chunk (`Platform*`, `BillingView-*`, etc.) in the OSS
  snapshot.
- **Open-source boundary**: `open-source-boundary.yaml` (frozen v1)
  lists proprietary paths; `scripts/ps1/sync-open-source.ps1` exports a
  clean OSS snapshot with a leak scan (proprietary files absent, no
  commercial imports, no `//go:build saas` tags).
- **.gitignore**: commercial sources are no longer ignored — they live in
  the private repo and are physically excluded from OSS snapshots.
- **M5 platform backend** (commercial, `-tags saas`): platform admin
  bootstrap, sessions, audit trail, tenant CRUD, quota/plan overrides,
  metrics (MRR/revenue breakdown), `50301` not-bootstrapped error code,
  `GET /v1/platform/audit/export` cursor endpoint.
- **Password strength policy**: minimum 10 chars with upper/lower/digit/
  special; enforced on platform bootstrap, tenant registration, and user
  create/change.

## Prior

- Prepared the public release boundary for Full AI-Native Development.
- Added the architecture boundary and non-goals specification.
- Added open-source community, security, and roadmap documents.

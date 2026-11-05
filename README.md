# AI Development Kernel

> Open-core AI development runtime: governance, task orchestration, policy
> enforcement, verification, and federated evidence — with optional commercial
> multi-tenant SaaS on top.

- Core license: **Apache-2.0** (this repository)
- Commercial license: **Proprietary** (SaaS billing, platform super-admin,
  standalone-saas bridge) — enabled via `-tags saas`
- Go 1.25+ · single binary gateway · embedded console SPA

## Three tiers

```
┌───────────────────────────────────────────────────────────┐
│  Open Core (Apache-2.0, this repo default build)          │
│  · taskpack / taskrun / taskgraph / mission / planner    │
│  · policy engine / review / verifier / audit / telemetry  │
│  · kernel-gateway HTTP runtime + console SPA              │
│  · local / OIDC / OSS auth                                │
├───────────────────────────────────────────────────────────┤
│  Commercial (Proprietary, -tags saas)                     │
│  · saas/ — multi-tenant DB, subscriptions, payments     │
│  · platform super-admin API (M5)                         │
│  · standalone-saas bridge (instance-per-tenant)         │
│  · billing, quota, audit export                           │
├───────────────────────────────────────────────────────────┤
│  Federation evidence (read-only, .gitignored)              │
│  · evidence/federation/ — per-milestone patch + HTTP     │
│    forensic logs, acceptance notes, screenshots           │
└───────────────────────────────────────────────────────────┘
```

## Build

```bash
# Open Core (default — Apache-2.0 licensed code only, no frontend embed)
go build ./...
go build -o kernel-gateway ./cmd/kernel-gateway

# Commercial (adds proprietary layer; requires private repo)
go build -tags saas -o kernel-gateway-saas ./cmd/kernel-gateway

# Commercial + embedded real SPA (run `npm run build` in console-spa/ first)
go build -tags "saas spa_embed" -o kernel-gateway-saas-spa ./cmd/kernel-gateway
```

Build tags:
- `saas` — commercial multi-tenant SaaS, platform admin, standalone-saas bridge.
- `spa_embed` — embed the built `console-spa/dist/` tree into the binary.
  Without this tag, `Files()` returns a tiny in-memory placeholder so the
  default build works on a fresh checkout with no `npm install` /
  `npm run build` step.

The two builds share the same neutral `main.go`; the commercial surface is
wired through `commercial.go` (hooks) with two implementations:
`commercial_saas.go` (`//go:build saas`) and `commercial_oss.go`
(`//go:build !saas`). The OSS build refuses `AI_KERNEL_AUTH_MODE=saas`
at startup with a clear "rebuild with -tags saas" message.

## Run (Open Core)

```bash
export AI_KERNEL_METHODOLOGY_ROOT=/path/to/methodpack
./kernel-gateway
# Gateway listens on :8088 by default; console SPA at /, health at /healthz.
```

## Run (Commercial)

```bash
export AI_KERNEL_AUTH_MODE=saas
export AI_KERNEL_SAAS_DB_PATH=./data/saas.db
export AI_KERNEL_PLATFORM_ADMIN_USERNAME=root
export AI_KERNEL_PLATFORM_ADMIN_PASSWORD='RootPass123!'
./kernel-gateway-saas
```

First start bootstraps the platform super-admin. Subsequent starts are
idempotent. Tenant users register via `POST /v1/saas/register`; platform
admins sign in via `POST /v1/platform/login`.

## Open-core boundary

- The frozen boundary list lives in [`open-source-boundary.yaml`](./open-source-boundary.yaml).
- `scripts/ps1/sync-open-source.ps1` exports a clean OSS snapshot to
  `-Destination` (default `E:\wt\kernel-oss`), physically excluding every
  proprietary path listed in the YAML and running a leak scan:
  - no proprietary file survives in the OSS tree;
  - no `.go` file imports `saas` or `bridges/standalone-saas`;
  - no `.go` file carries `//go:build saas`.
- OSS repository URL: `https://github.com/ai-development-foundation/kernel`
  (placeholder).
- Commercial repository URL: private, contact `license@ai-development.local`
  for access.

## Repository layout

```
cmd/kernel-gateway/   HTTP runtime (neutral + commercial hooks)
kernel/               gateway / host / workflow / sharedstate
saas/                 [proprietary, -tags saas]
auth/                 authenticators (saas.go is proprietary)
bridges/             ai-os-python, gerp-java, oa-demo, standalone-saas/
taskpack/ taskrun/ taskgraph/ mission/ planner/ policy/ review/ verifier/
console-spa/         embedded Vue 3 console (platform/ views proprietary)
evidence/             federation per-milestone artifacts (gitignored)
scripts/ps1/          ops scripts incl. sync-open-source.ps1
```

## Contributing

See [CONTRIBUTING.md](./CONTRIBUTING.md). Security reports:
[SECURITY.md](./SECURITY.md). Code of conduct:
[CODE_OF_CONDUCT.md](./CODE_OF_CONDUCT.md). Release history:
[CHANGELOG.md](./CHANGELOG.md).

# Contributing

Thanks for improving AI Development Kernel.

## Contribution boundary

This repository accepts language-neutral project semantics, contracts, Kernel
code, SDKs, examples, verification, documentation, and release tooling.

Do not submit customer data, credentials, private deployment configuration,
copied proprietary code, or domain truth owned by another project.

### Open-core rule

- **Open Core contributions** (default build, `go build ./...`) are welcome
  under Apache-2.0.
- **Commercial / SaaS contributions** are tracked in the private repository.
  If you are adding a new commercial Go file, mark it with `//go:build saas`
  and list it in `open-source-boundary.yaml` under `proprietary.go` so the
  sync script keeps it out of OSS snapshots.
- Never import `saas` or `bridges/standalone-saas` from a build-tag-free
  file. Use the hook functions in `cmd/kernel-gateway/commercial.go`.

## Before opening a pull request

1. Open an issue first for a contract or behavior change.
2. Keep changes focused and preserve backward compatibility where possible.
3. Add or update tests for changed behavior.
4. Run both verification paths:
   ```bash
   go build ./... && go test ./...
   go build -tags saas ./... && go test -tags saas ./...
   go vet ./... && go vet -tags saas ./...
   ```
   The default build does **not** require `npm run build`; the
   `console-spa/dist/` embed is gated behind `-tags spa_embed`. Only add
   `spa_embed` when you intend to ship a binary with the real UI embedded.
5. If you touched `open-source-boundary.yaml`, run
   `scripts/ps1/sync-open-source.ps1` and confirm the leak scan passes.
6. Explain any contract version or migration impact.

## Contribution license

By submitting a contribution, you agree that it is licensed under the Apache
License 2.0.

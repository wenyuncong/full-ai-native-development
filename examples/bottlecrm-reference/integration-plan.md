# Fork and Branch Execution Plan

This plan is executed in an operator-owned fork, not inside AI Development
Kernel and not against the upstream repository.

## 1. Create the fork

Fork `MicroPyramid/Django-CRM` through the Git hosting UI. Before any public
redistribution, confirm the fork contains the upstream `LICENSE` and retain
required copyright notices.

Record the upstream source commit from `source.json` in the fork README or
release evidence.

## 2. Create the reference branch

```powershell
git checkout -b ai-native-reference
git push -u origin ai-native-reference
```

Do not merge this branch into the upstream default branch. A pull request to
upstream is optional and may contain only generic improvements acceptable to
the upstream maintainers.

## 3. Add only a sidecar integration boundary

Place integration files under `integration/ai-native/`:

```text
integration/ai-native/
  project-map.json
  kernel-host.json
  ai-native-project.json
  adapters/
  metrics/
  README.md
```

Copy declarations from this Kernel reference package, then replace planned
entries only after the actual BottleCRM endpoint, role, test, and evidence
references have been verified.

Do not copy Kernel source into the SaaS repository. Consume an SDK, CLI,
container, or network Gateway instead.

## 4. Two delivery milestones

### M1: Read-only

- Read customer and opportunity data through the SaaS's authorized API.
- Emit Host capability metadata and evidence references.
- Run baseline and post-adoption timing with the same fixture and workload.
- Verify unauthorized requests are rejected.

### M2: One confirmed write

- Add only `bottlecrm.task.create`.
- Require existing SaaS authorization plus Gateway confirmation.
- Prove idempotent replay, audit evidence, failure behavior, and documented
  rollback.

No finance, inventory, billing, bulk update, or destructive command belongs in
this reference case.

## 5. Evidence publication

Commit source-free JSON and Markdown reports:

```text
integration/ai-native/metrics/baseline.json
integration/ai-native/metrics/post-adoption.json
integration/ai-native/metrics/comparison.md
integration/ai-native/evidence/read-only-validation.json
integration/ai-native/evidence/write-command-validation.json
```

Remove tokens, personal data, customer data, and internal URLs before pushing.
Use a fixed synthetic fixture. The comparison must name machine constraints,
software versions, warmup count, measured iterations, and limitations.


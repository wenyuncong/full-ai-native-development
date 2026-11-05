# Kernel Adopter Rules

## Start Here

1. Read `project-map.json`.
2. Run `kernel validate .`.
3. Configure external methodology and runtime roots in `config/sources.local.json`.
4. Use `kernel resolve-context config/sources.local.json --task "<task>"` before changing code.

## Boundaries

- This project owns its domain facts, data, code, and release decisions.
- External rules and skills remain read-only source assets.
- Kernel Host pages, adapters, and prompts do not become a second source of business truth.
- Every change needs declared scope, verification, and Git evidence.

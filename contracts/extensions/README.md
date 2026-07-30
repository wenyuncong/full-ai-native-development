# Domain Extensions

Extensions declare domain-owned capabilities without moving their business semantics into the kernel.

Each extension should provide:

- the command name and request/response schema;
- required roles and confirmation behavior;
- the target system's immutable execution reference;
- evidence references that a verifier can resolve;
- compatibility versioning.

The kernel may validate the envelope and policy, but it must not infer inventory, accounting, approval, cognition, or training rules from an extension.

The first concrete extension is `gerp-access-profile-read.schema.json`. It maps to GERP's authenticated, read-only runtime access profile endpoint and does not accept any payload fields.

`aios-agent-run-safe.schema.json` is a bounded AI-OS action contract. It is
not a generic agent prompt or tool command envelope: the action enum and
payload fields are intentionally small, and AI-OS remains the authority for
agent routing, cognition, models, training, and durable execution evidence.

# Roadmap

## v0.1 Release Candidate

- Publish the Full AI-Native Development Architecture boundary and non-goals.
- Publish Kernel contracts, command governance, Host, TaskGraph, evidence,
  SDKs, examples, and Docker development deployment.
- Provide reproducible local validation and explicit release limitations.

## v0.1 Stable

- Complete public release reproducibility checks.
- Publish benchmark methodology and local evidence.
- Establish issue, RFC, compatibility, and security response processes.

## v0.2 Interpretation Layer

- Define structured result goals, constraints, acceptance, and ambiguity
  confirmation.
- Produce reviewable domain and capability maps from declared project context.
- Add standard templates for domain services, atomic capabilities, aggregate
  reads, command boundaries, and frontend Host integration.

## v0.3 Execution Interoperability

- Prove equivalent bounded execution through more than one Code Harness or
  Agent Runtime.
- Improve task planning, review, evidence, and recovery interoperability.

## Later

- External adopter evidence.
- Production multi-node and immutable-audit evidence.
- Optional managed service and enterprise adapters.
- Multi-tenant hosted control plane (one instance serving multiple organizations) is deferred until trigger conditions (real managed-service operator / confirmed open roadmap) are met; v0.x fixes the single-tenant, instance-per-adopter form and reserves seams for future multi-tenancy (see ADR-002).
- A full frontend administration console is deferred until real adoption demand drives it; the embedded console stays a read-only governance board with an extensible skeleton, while command execution and approval confirmation go through CLI, SDK, API, or MCP (see ADR-002).

This roadmap is directional. No item implies an implementation deadline or a
production capability before its verification evidence exists.

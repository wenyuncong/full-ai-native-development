# AI-Native Development Kernel Progress and Release Readiness

## Positioning

AI Development Kernel is a neutral control plane for full AI-native development. It provides AI-recognizable project declarations, Project Map, Host capability manifests, Agent Adapters, Mission, TaskGraph, TaskRun, scheduling, review closure, audit, evidence, verification, and multi-language SDKs.

It does not own model inference, agent reasoning, training, internal planning state, or adopter domain truth. AI-OS, Codex, Claude, GPT, local models, and future runtimes connect through contracts.

## Completed Capabilities

- AI-native project standard and `ai-native-project.json`.
- Project Map, Host manifest, Workflow, and Agent Adapter standards.
- Mission, TaskGraph, TaskRun, Scheduler, Review/Closure, and Audit control state.
- Redis CAS shared state for Mission, TaskGraph, Scheduler, TaskRun, Review, and Audit.
- Redis idempotency claim with pending fencing, completed replay, and abort/reclaim behavior.
- Audit chain with local SHA-256 append integrity, optional HMAC, anchors, archive, and sequence/hash recomputation after Redis CAS conflict.
- Multi-language SDKs for Go, Node, Python, Java, and .NET.
- Independent adopter example: Delivery Board.
- Copyable adopter template: `examples/adopter-scaffold/template`.

## Current Release Gates

```powershell
pwsh .\scripts\ps1\install-dotnet-sdk.ps1 -SkipInstall
pwsh .\scripts\ps1\verify-sdk-compatibility.ps1 -RequireAll
pwsh .\scripts\ps1\verify-third-party-adoption.ps1
pwsh .\scripts\ps1\run-local-benchmark.ps1
pwsh .\scripts\ps1\verify-kernel-self-adoption.ps1 -RequireAllSdk
& "C:\Program Files\Go\bin\go.exe" test ./... -count=1
git diff --check
```

## Current Release Package

Generate a local release package with:

```powershell
pwsh .\scripts\ps1\package-release.ps1
```

Run the one-command conformance suite:

```powershell
pwsh .\scripts\ps1\verify-conformance.ps1 -IncludeEnvironment
```

Versioned artifacts are written under `dist/<version>/`: source package,
Windows runtime package, SDK package, release manifest, SHA-256 checksums, and
release evidence. This is suitable for local distribution, third-party trial,
and adoption verification. It remains local release-candidate evidence, not
proof of production HA or public notarized release.

## Claims Supported Today

- The project has a verifiable control-plane foundation for full AI-native development.
- Any adopter can start from standard manifests, templates, SDKs, and verification gates.
- A third-party Agent/project adoption example is present and checked automatically.
- Shared control state has local failure-injection evidence.
- Multi-language SDKs have release-grade local verification.

## Claims Not Yet Supported

- Full production multi-node HA.
- Remote immutable audit storage, public notarization, or public-key non-repudiation.
- External production adoption by an independent organization.
- Kernel-owned model inference, agent reasoning, training, or adopter domain rules.

## Next Stage

1. Run multi-process Gateway stress tests against a real Redis-compatible store.
2. Publish benchmark results and test methodology.
3. Add at least one independent adopter outside this repository.
4. Add container release, SBOM, signing, and security baseline scanning.
5. Freeze a release branch and generate versioned release evidence.

# AI-Native Development Kernel Release Checklist

## Local Release

Run the conformance suite:

```powershell
pwsh .\scripts\ps1\verify-conformance.ps1 -IncludeEnvironment
```

Generate release packages:

```powershell
pwsh .\scripts\ps1\package-release.ps1
```

Required local outputs:

- `dist/<version>/ai-development-kernel-<version>-source.zip`
- `dist/<version>/ai-development-kernel-<version>-windows-amd64.zip`
- `dist/<version>/ai-development-kernel-<version>-sdk.zip`
- `dist/<version>/release-manifest.json`
- `dist/<version>/checksums.sha256`
- `dist/<version>/release-evidence.json`

## Adoption Release

An adopter should verify:

- AI-native project manifest exists and validates.
- Project Map declares goals, truth boundaries, capabilities, tasks, and evidence.
- Host manifest declares atomic capabilities.
- Agent Adapter declares native or third-party runtime integration.
- Mission and TaskGraph are valid and persisted as neutral control records.
- SDK or Bridge integration calls Kernel contracts without copying Kernel source.
- Evidence is generated for completed work.

## Optional Production Evidence

These items require extra local or external environment support:

- Container image build and runtime smoke test.
- Real Redis or compatible shared-state validation.
- SBOM generation.
- Artifact signing.
- External independent adopter evidence.
- Public benchmark methodology and results.

If the machine does not have the required tools, keep the item blocked in the
environment report instead of claiming completion.

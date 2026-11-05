# BottleCRM AI-Native Reference Modernization

This directory is a source-free reference package for modernizing an external
open-source SaaS project with AI Development Kernel.

It does not copy BottleCRM source code and does not claim upstream adoption.
The actual application remains an independent fork or checkout owned by the
operator running the experiment.

## Upstream pin

- Repository: `https://github.com/MicroPyramid/Django-CRM`
- Pinned branch: `master`
- Pinned commit: `989dc0373444a152ddb951588406f4e93e38c6ee`
- Upstream license: MIT, verify again in the fork before redistribution.

## Experiment boundary

The first pass is deliberately read-only:

- discover customer, lead, opportunity, task, and ticket capabilities;
- expose capability metadata through a Host manifest;
- collect baseline API and UI timing;
- validate authorization and evidence references;
- do not write business data;
- do not replace the application's database, domain services, or permissions.

The second pass may add one low-risk command, such as creating a task, only
after the read-only pass has evidence and a rollback procedure. The command
must pass through Command Gateway confirmation, authorization, idempotency,
audit, and evidence recording.

## External fork workflow

```text
upstream master
  -> operator fork
  -> branch ai-native-reference
  -> add integration/ai-native/
  -> run baseline and post-adoption metrics
  -> publish evidence and a reproducible report
  -> optionally open an upstream PR for isolated improvements
```

The upstream project is not modified by this Kernel repository. An upstream
pull request is optional and is not an acceptance requirement for the
reference case.

## Local checks

From the Kernel repository:

```powershell
pwsh .\scripts\ps1\verify-bottlecrm-reference.ps1
```

The check validates the pinned source declaration, adoption contracts,
read-only boundary, and metric schema. It does not claim that the external
application is running.


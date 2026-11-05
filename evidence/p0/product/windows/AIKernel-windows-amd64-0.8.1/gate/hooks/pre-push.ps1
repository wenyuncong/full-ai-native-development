# Git pre-push hook (PowerShell): block push unless audit chain valid.
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$env:KERNEL_GATE_TAG = "pre-push"
& (Join-Path $here "gate-check.ps1") -Tag "pre-push"
exit $LASTEXITCODE

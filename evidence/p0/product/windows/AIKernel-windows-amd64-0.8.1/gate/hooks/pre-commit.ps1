# Git pre-commit hook (PowerShell): block commit unless audit chain valid.
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$env:KERNEL_GATE_TAG = "pre-commit"
& (Join-Path $here "gate-check.ps1") -Tag "pre-commit"
exit $LASTEXITCODE

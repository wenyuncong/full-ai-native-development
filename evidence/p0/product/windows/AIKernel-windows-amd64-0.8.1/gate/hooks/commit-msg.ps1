# Git commit-msg hook (PowerShell): block commit unless audit chain valid.
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$env:KERNEL_GATE_TAG = "commit-msg"
& (Join-Path $here "gate-check.ps1") -Tag "commit-msg"
exit $LASTEXITCODE

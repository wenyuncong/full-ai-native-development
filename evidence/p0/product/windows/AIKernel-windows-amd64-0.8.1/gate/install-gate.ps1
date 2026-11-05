<#
.SYNOPSIS
  One-shot install of the kernel audit gate into a git repo (Windows).

.DESCRIPTION
  Creates <repo>\.githooks\ with gate-check.ps1 + pre-commit/pre-push/commit-msg
  and sets git core.hooksPath to that directory. Also installs the bash
  variants (Git for Windows runs them via its bundled bash). Idempotent.

  Install-Gate.ps1 [-RepoRoot <path>]
#>
param(
  [string]$RepoRoot = "."
)

$ErrorActionPreference = "Stop"
$RepoRoot = (Resolve-Path -LiteralPath $RepoRoot).Path
if (-not (Test-Path -LiteralPath (Join-Path $RepoRoot ".git"))) {
  Write-Error "not a git repository (no .git): $RepoRoot"; exit 2
}

$src = Split-Path -Parent $MyInvocation.MyCommand.Path
$hooksDir = Join-Path $RepoRoot ".githooks"
New-Item -ItemType Directory -Force -Path $hooksDir | Out-Null

# Bash variants (Git for Windows executes these).
Copy-Item -LiteralPath (Join-Path $src "gate-check.sh")      -Destination (Join-Path $hooksDir "gate-check.sh") -Force
Copy-Item -LiteralPath (Join-Path $src "hooks\pre-commit.sh") -Destination (Join-Path $hooksDir "pre-commit") -Force
Copy-Item -LiteralPath (Join-Path $src "hooks\pre-push.sh")   -Destination (Join-Path $hooksDir "pre-push") -Force
Copy-Item -LiteralPath (Join-Path $src "hooks\commit-msg.sh") -Destination (Join-Path $hooksDir "commit-msg") -Force
# PowerShell variants (for CI / manual invocation).
Copy-Item -LiteralPath (Join-Path $src "gate-check.ps1")      -Destination (Join-Path $hooksDir "gate-check.ps1") -Force
Copy-Item -LiteralPath (Join-Path $src "hooks\pre-commit.ps1") -Destination (Join-Path $hooksDir "pre-commit.ps1") -Force
Copy-Item -LiteralPath (Join-Path $src "hooks\pre-push.ps1")   -Destination (Join-Path $hooksDir "pre-push.ps1") -Force
Copy-Item -LiteralPath (Join-Path $src "hooks\commit-msg.ps1") -Destination (Join-Path $hooksDir "commit-msg.ps1") -Force

& git -C $RepoRoot config core.hooksPath .githooks

Write-Host "kernel-gate installed into $RepoRoot"
Write-Host "  hooks dir : $hooksDir"
Write-Host "  core.hooksPath = .githooks"
Write-Host "  gateway    : `$env:AI_KERNEL_GATEWAY_URL (default http://127.0.0.1:8088)"
Write-Host "Uninstall: git -C $RepoRoot config --unset core.hooksPath"

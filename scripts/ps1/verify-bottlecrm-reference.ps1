<#
.SYNOPSIS
Validates the source-free BottleCRM reference modernization package.

.DESCRIPTION
Checks Kernel contracts and the declared external-source boundary. This script
does not clone, modify, or start the upstream application.
#>

[CmdletBinding()]
param()

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
  (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)
$referenceRoot = Join-Path $repositoryRoot "examples\bottlecrm-reference"
$goCandidates = @(
  (Join-Path $env:ProgramFiles "Go\bin\go.exe"),
  (Get-Command go.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue)
) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
$go = $goCandidates | Select-Object -First 1
if (-not $go) {
  throw "Go toolchain was not found."
}

$source = Get-Content -LiteralPath (Join-Path $referenceRoot "source.json") -Raw | ConvertFrom-Json
if ($source.repository -ne "https://github.com/MicroPyramid/Django-CRM") {
  throw "Unexpected upstream repository: $($source.repository)"
}
if ($source.branch -ne "master") {
  throw "Unexpected upstream branch: $($source.branch)"
}
if ($source.commit -notmatch "^[0-9a-f]{40}$") {
  throw "Upstream commit must be a full Git SHA."
}
if ($source.license -ne "MIT") {
  throw "Reference package expects an MIT upstream declaration."
}

Push-Location $repositoryRoot
try {
  & $go run ./cmd/kernel validate $referenceRoot
  & $go run ./cmd/kernel verify-ai-native $referenceRoot
  & $go run ./cmd/kernel validate-project-map (Join-Path $referenceRoot "project-map.json")
  & $go run ./cmd/kernel validate-agent-adapter (Join-Path $referenceRoot "adapters\project-native-agent.json")
  & $go run ./cmd/kernel validate-agent-adapter (Join-Path $referenceRoot "adapters\third-party-agent.json")
} finally {
  Pop-Location
}

Write-Output "BottleCRM reference package validation passed: $referenceRoot"


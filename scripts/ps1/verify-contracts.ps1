<#
.SYNOPSIS
Verifies the versioned JSON contracts without external package downloads.
#>

[CmdletBinding()]
param()

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
  (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)
$goCandidates = @(
  (Join-Path $env:ProgramFiles "Go\bin\go.exe"),
  (Get-Command go.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue)
) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
$go = $goCandidates | Select-Object -First 1
if (-not $go) {
  throw "Go toolchain was not found. Install Go or add go.exe to PATH."
}

$schemaFiles = Get-ChildItem -LiteralPath (Join-Path $repositoryRoot "contracts") -Recurse -Filter *.json
foreach ($schemaFile in $schemaFiles) {
  Get-Content -LiteralPath $schemaFile.FullName -Raw -Encoding UTF8 | ConvertFrom-Json | Out-Null
}

Push-Location $repositoryRoot
try {
  & $go test ./contracts/...
  if ($LASTEXITCODE -ne 0) {
    throw "Contract validation tests failed."
  }
} finally {
  Pop-Location
}

Write-Host "Contract verification passed." -ForegroundColor Green

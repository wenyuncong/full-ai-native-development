<#
.SYNOPSIS
Verifies that AI Development Kernel adopts its own AI-native project standard.

.DESCRIPTION
Runs only local, read-only verification. The optional report is written under
evidence/runtime, which is intentionally ignored because it includes local paths
and timestamps.
#>

[CmdletBinding()]
param(
  [switch]$RequireAllSdk,
  [string]$Output = ""
)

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
  throw "Go toolchain was not found."
}
$goPackages = @(& $go list ./... | Where-Object { $_ -notmatch "/temp/" })
if ($goPackages.Count -eq 0) {
  throw "No Go packages were found."
}

$checks = [System.Collections.Generic.List[object]]::new()
function Invoke-Check {
  param([string]$Id, [bool]$Required, [scriptblock]$Action)
  try {
    & $Action
    if ($LASTEXITCODE -ne 0) {
      throw "exit code $LASTEXITCODE"
    }
    $checks.Add([pscustomobject]@{ id = $Id; required = $Required; status = "passed"; passed = $true })
  } catch {
    $checks.Add([pscustomobject]@{
      id = $Id; required = $Required; status = "failed"; passed = $false; summary = $_.Exception.Message
    })
  }
}

function Invoke-SdkCompatibilityCheck {
  $sdkOutput = & (Join-Path $repositoryRoot "scripts\ps1\verify-sdk-compatibility.ps1") | Out-String
  if ($LASTEXITCODE -ne 0) {
    throw "SDK compatibility verification failed with exit code $LASTEXITCODE"
  }
  $sdk = $sdkOutput | ConvertFrom-Json
  if ($sdk.passed) {
    $checks.Add([pscustomobject]@{
      id = "sdk-compatibility"; required = $false; status = "passed"; passed = $true
    })
  } else {
    $blocked = @($sdk.checks | Where-Object { -not $_.passed } | ForEach-Object { $_.id }) -join ", "
    $checks.Add([pscustomobject]@{
      id = "sdk-compatibility"; required = $false; status = "blocked"; passed = $false
      summary = "Release-grade SDK validation is blocked: $blocked"
    })
  }
}

Push-Location $repositoryRoot
try {
  Invoke-Check "ai-native-manifest" $true { & $go run ./cmd/kernel verify-ai-native . }
  Invoke-Check "adoption-structure" $true { & $go run ./cmd/kernel verify-adoption . }
  Invoke-Check "third-party-adoption" $true {
    & (Join-Path $repositoryRoot "scripts\ps1\verify-third-party-adoption.ps1")
  }
  Invoke-Check "shared-state-failure-injection" $true {
    & $go test ./kernel/sharedstate -count=1
  }
  Invoke-SdkCompatibilityCheck
  Invoke-Check "contracts" $true { & (Join-Path $repositoryRoot "scripts\ps1\verify-contracts.ps1") }
  if ($RequireAllSdk) {
    Invoke-Check "sdk-compatibility-release" $true {
      & (Join-Path $repositoryRoot "scripts\ps1\verify-sdk-compatibility.ps1") -RequireAll
    }
  }
  Invoke-Check "go-tests" $true { & $go test @goPackages }
} finally {
  Pop-Location
}

$requiredFailures = @($checks | Where-Object { $_.required -and -not $_.passed })
$result = [pscustomobject]@{
  project = "ai-development-kernel"
  checkedAt = [DateTime]::UtcNow.ToString("o")
  passed = ($requiredFailures.Count -eq 0)
  checks = @($checks)
}
$result | ConvertTo-Json -Depth 5

if (-not [string]::IsNullOrWhiteSpace($Output)) {
  $outputPath = [System.IO.Path]::GetFullPath($Output)
  $parent = Split-Path -Parent $outputPath
  if ($parent) {
    New-Item -ItemType Directory -Path $parent -Force | Out-Null
  }
  $result | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $outputPath -Encoding UTF8
}
if (-not $result.passed) {
  throw "Kernel self-adoption verification failed."
}

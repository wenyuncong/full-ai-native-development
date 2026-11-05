<#
.SYNOPSIS
Runs the local AI Development Kernel conformance suite.

.DESCRIPTION
Combines contract, AI-native self-adoption, third-party adoption, shared-state
failure injection, SDK compatibility, Go tests, release packaging, and optional
environment capability checks into one machine-readable report.
#>

[CmdletBinding()]
param(
  [string]$Output = "",
  [switch]$SkipReleasePackage,
  [switch]$IncludeGoBenchmarks,
  [switch]$IncludeEnvironment
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
  (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)

if ([string]::IsNullOrWhiteSpace($Output)) {
  $stamp = [DateTime]::UtcNow.ToString("yyyyMMddTHHmmssZ")
  $Output = Join-Path $repositoryRoot "evidence\runtime\conformance-$stamp.json"
}

function Find-Go {
  $goCandidates = @(
    (Join-Path $env:ProgramFiles "Go\bin\go.exe"),
    (Get-Command go.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue),
    (Get-Command go -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue)
  ) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
  return ($goCandidates | Select-Object -First 1)
}

$go = Find-Go
if (-not $go) {
  throw "Go toolchain was not found."
}
$goPackages = @(& $go list ./... | Where-Object { $_ -notmatch "/temp/" })
if ($goPackages.Count -eq 0) {
  throw "No Go packages were found."
}

$checks = [System.Collections.Generic.List[object]]::new()

function Invoke-ConformanceCheck {
  param(
    [string]$Id,
    [bool]$Required,
    [scriptblock]$Action
  )
  $started = [DateTime]::UtcNow
  $timer = [System.Diagnostics.Stopwatch]::StartNew()
  try {
    $outputText = (& $Action 2>&1 | Out-String).Trim()
    $timer.Stop()
    if ($LASTEXITCODE -ne 0) {
      throw "exit code $LASTEXITCODE"
    }
    $checks.Add([pscustomobject]@{
      id = $Id
      required = $Required
      status = "passed"
      passed = $true
      startedAt = $started.ToString("o")
      durationMs = [math]::Round($timer.Elapsed.TotalMilliseconds, 2)
      summary = if ([string]::IsNullOrWhiteSpace($outputText)) { "Check passed." } else { (($outputText -split "`r?`n")[-1]) }
    })
  } catch {
    $timer.Stop()
    $checks.Add([pscustomobject]@{
      id = $Id
      required = $Required
      status = "failed"
      passed = $false
      startedAt = $started.ToString("o")
      durationMs = [math]::Round($timer.Elapsed.TotalMilliseconds, 2)
      summary = $_.Exception.Message
    })
  }
}

function Invoke-OptionalEnvironmentCheck {
  $started = [DateTime]::UtcNow
  $timer = [System.Diagnostics.Stopwatch]::StartNew()
  try {
    $outputText = (& (Join-Path $repositoryRoot "scripts\ps1\verify-release-environment.ps1") 2>&1 | Out-String).Trim()
    $timer.Stop()
    if ($LASTEXITCODE -ne 0) {
      throw "exit code $LASTEXITCODE"
    }
    $environment = $outputText | ConvertFrom-Json
    $blocked = @($environment.capabilities | Where-Object { $_.status -eq "blocked" })
    if ($blocked.Count -gt 0) {
      $checks.Add([pscustomobject]@{
        id = "release-environment"
        required = $false
        status = "blocked"
        passed = $false
        startedAt = $started.ToString("o")
        durationMs = [math]::Round($timer.Elapsed.TotalMilliseconds, 2)
        summary = "Optional release capabilities are blocked: $($blocked.id -join ', ')"
      })
    } else {
      $checks.Add([pscustomobject]@{
        id = "release-environment"
        required = $false
        status = "passed"
        passed = $true
        startedAt = $started.ToString("o")
        durationMs = [math]::Round($timer.Elapsed.TotalMilliseconds, 2)
        summary = "All optional release environment capabilities are available."
      })
    }
  } catch {
    $timer.Stop()
    $checks.Add([pscustomobject]@{
      id = "release-environment"
      required = $false
      status = "failed"
      passed = $false
      startedAt = $started.ToString("o")
      durationMs = [math]::Round($timer.Elapsed.TotalMilliseconds, 2)
      summary = $_.Exception.Message
    })
  }
}

Push-Location $repositoryRoot
try {
  Invoke-ConformanceCheck "contracts" $true {
    & (Join-Path $repositoryRoot "scripts\ps1\verify-contracts.ps1")
  }
  Invoke-ConformanceCheck "ai-native-self-adoption" $true {
    & $go run ./cmd/kernel verify-ai-native .
  }
  Invoke-ConformanceCheck "adoption-structure" $true {
    & $go run ./cmd/kernel verify-adoption .
  }
  Invoke-ConformanceCheck "third-party-adoption" $true {
    & (Join-Path $repositoryRoot "scripts\ps1\verify-third-party-adoption.ps1")
  }
  Invoke-ConformanceCheck "shared-state-failure-injection" $true {
    & $go test ./kernel/sharedstate -count=1
  }
  Invoke-ConformanceCheck "redis-compatible-shared-state" $false {
    & (Join-Path $repositoryRoot "scripts\ps1\verify-redis-compatible-state.ps1")
  }
  Invoke-ConformanceCheck "sdk-release-compatibility" $true {
    & (Join-Path $repositoryRoot "scripts\ps1\verify-sdk-compatibility.ps1") -RequireAll
  }
  Invoke-ConformanceCheck "kernel-self-adoption-gate" $true {
    & (Join-Path $repositoryRoot "scripts\ps1\verify-kernel-self-adoption.ps1") -RequireAllSdk
  }
  Invoke-ConformanceCheck "go-tests" $true {
    & $go test @goPackages -count=1
  }
  Invoke-ConformanceCheck "whitespace-check" $true {
    git diff --check
  }
  if (-not $SkipReleasePackage) {
    Invoke-ConformanceCheck "release-package" $true {
      if ($IncludeGoBenchmarks) {
        & (Join-Path $repositoryRoot "scripts\ps1\package-release.ps1") -IncludeGoBenchmarks
      } else {
        & (Join-Path $repositoryRoot "scripts\ps1\package-release.ps1")
      }
    }
  }
  if ($IncludeEnvironment) {
    Invoke-OptionalEnvironmentCheck
  }
} finally {
  Pop-Location
}

$requiredFailures = @($checks | Where-Object { $_.required -and -not $_.passed })
$result = [pscustomobject]@{
  project = "ai-development-kernel"
  checkedAt = [DateTime]::UtcNow.ToString("o")
  passed = ($requiredFailures.Count -eq 0)
  scope = "local-ai-native-conformance"
  limitations = @(
    "Local conformance only",
    "Does not prove production multi-node HA",
    "Does not prove external independent production adoption",
    "Does not replace adopter domain tests or release approval"
  )
  checks = @($checks)
}
$json = $result | ConvertTo-Json -Depth 8
$json

$outputPath = [System.IO.Path]::GetFullPath($Output)
$parent = Split-Path -Parent $outputPath
if ($parent) {
  New-Item -ItemType Directory -Path $parent -Force | Out-Null
}
$json | Set-Content -LiteralPath $outputPath -Encoding UTF8

if (-not $result.passed) {
  throw "Local conformance verification failed."
}

<#
.SYNOPSIS
Runs local AI Development Kernel readiness and benchmark checks.

.DESCRIPTION
Creates a machine-readable benchmark/readiness report under evidence/benchmark.
The script is local-only: it does not start external projects, require cloud
services, or claim production multi-node HA.
#>

[CmdletBinding()]
param(
  [string]$Output = "",
  [switch]$IncludeGoBenchmarks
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
if ([string]::IsNullOrWhiteSpace($Output)) {
  $stamp = [DateTime]::UtcNow.ToString("yyyyMMddTHHmmssZ")
  $Output = Join-Path $repositoryRoot "evidence\benchmark\local-benchmark-$stamp.json"
}

$checks = [System.Collections.Generic.List[object]]::new()

function Invoke-TimedCheck {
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
    $summary = switch ($Id) {
      "sdk-release-compatibility" { "All published SDK compatibility checks passed." }
      "third-party-adoption" { "Third-party adopter verification passed." }
      default {
        if ([string]::IsNullOrWhiteSpace($outputText)) { "Check passed." } else { (($outputText -split "`r?`n")[-1]) }
      }
    }
    $checks.Add([pscustomobject]@{
      id = $Id
      required = $Required
      status = "passed"
      passed = $true
      startedAt = $started.ToString("o")
      durationMs = [math]::Round($timer.Elapsed.TotalMilliseconds, 2)
      summary = $summary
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

Push-Location $repositoryRoot
try {
  Invoke-TimedCheck "sdk-release-compatibility" $true {
    & (Join-Path $repositoryRoot "scripts\ps1\verify-sdk-compatibility.ps1") -RequireAll
  }
  Invoke-TimedCheck "shared-state-failure-injection" $true {
    & $go test ./kernel/sharedstate -count=1
  }
  Invoke-TimedCheck "third-party-adoption" $true {
    & (Join-Path $repositoryRoot "scripts\ps1\verify-third-party-adoption.ps1")
  }
  if ($IncludeGoBenchmarks) {
    Invoke-TimedCheck "go-benchmarks" $false {
      & $go test @goPackages -run '^$' -bench . -benchmem
    }
  }
} finally {
  Pop-Location
}

$requiredFailures = @($checks | Where-Object { $_.required -and -not $_.passed })
$result = [pscustomobject]@{
  project = "ai-development-kernel"
  checkedAt = [DateTime]::UtcNow.ToString("o")
  passed = ($requiredFailures.Count -eq 0)
  scope = "local-readiness-and-benchmark"
  limitations = @(
    "Local machine timing only",
    "Does not claim production multi-node HA",
    "Does not exercise a real Redis cluster or cross-machine failover"
  )
  checks = @($checks)
}

$outputPath = [System.IO.Path]::GetFullPath($Output)
$parent = Split-Path -Parent $outputPath
if ($parent) {
  New-Item -ItemType Directory -Path $parent -Force | Out-Null
}
$json = $result | ConvertTo-Json -Depth 6
$json | Set-Content -LiteralPath $outputPath -Encoding UTF8
$json
if (-not $result.passed) {
  throw "Local benchmark/readiness checks failed."
}

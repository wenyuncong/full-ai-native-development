<#
.SYNOPSIS
Verifies that an independent adopter can use the Kernel AI-native contracts.

.DESCRIPTION
Runs local, read-only checks for the Delivery Board reference adopter. The
checks prove that a separate project can declare AI recognition, native and
third-party Agent adapters, neutral Mission and TaskGraph control artifacts,
and a backend that consumes Kernel SDK output without copying Kernel runtime
truth into the adopter.
#>

[CmdletBinding()]
param(
  [string]$Project = "",
  [string]$Output = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
  (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)
if ([string]::IsNullOrWhiteSpace($Project)) {
  $Project = Join-Path $repositoryRoot "examples\delivery-board"
}
$projectRoot = [System.IO.Path]::GetFullPath($Project)

$goCandidates = @(
  (Join-Path $env:ProgramFiles "Go\bin\go.exe"),
  (Get-Command go.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue)
) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
$go = $goCandidates | Select-Object -First 1
if (-not $go) {
  throw "Go toolchain was not found."
}

$checks = [System.Collections.Generic.List[object]]::new()

function Invoke-Check {
  param([string]$Id, [bool]$Required, [scriptblock]$Action)
  try {
    $outputText = (& $Action 2>&1 | Out-String).Trim()
    if ($LASTEXITCODE -ne 0) {
      throw "exit code $LASTEXITCODE"
    }
    $summary = if ($Id -eq "adoption-report") {
      "Adoption report generated and required checks passed."
    } elseif ([string]::IsNullOrWhiteSpace($outputText)) {
      "Check passed."
    } else {
      ($outputText -split "`r?`n")[-1]
    }
    $checks.Add([pscustomobject]@{ id = $Id; required = $Required; status = "passed"; passed = $true; summary = $summary })
  } catch {
    $checks.Add([pscustomobject]@{
      id = $Id
      required = $Required
      status = "failed"
      passed = $false
      summary = $_.Exception.Message
    })
  }
}

Push-Location $repositoryRoot
try {
  Invoke-Check "adopter-structure" $true {
    & $go run ./cmd/kernel validate $projectRoot
  }
  Invoke-Check "project-map" $true {
    & $go run ./cmd/kernel validate-project-map (Join-Path $projectRoot "project-map.json")
  }
  Invoke-Check "ai-native-project" $true {
    & $go run ./cmd/kernel verify-ai-native $projectRoot
  }
  Invoke-Check "native-agent-adapter" $true {
    & $go run ./cmd/kernel validate-agent-adapter (Join-Path $projectRoot "adapters\project-native-agent.json")
  }
  Invoke-Check "third-party-agent-adapter" $true {
    & $go run ./cmd/kernel validate-agent-adapter (Join-Path $projectRoot "adapters\third-party-agent.json")
  }
  Invoke-Check "mission-contract" $true {
    & $go run ./cmd/kernel validate-mission (Join-Path $projectRoot "missions\delivery-board-readiness.json")
  }
  Invoke-Check "taskgraph-contract" $true {
    & $go run ./cmd/kernel validate-taskgraph (Join-Path $projectRoot "taskgraphs\delivery-board-readiness.json")
  }
  Invoke-Check "adoption-report" $true {
    & $go run ./cmd/kernel verify-adoption $projectRoot
  }
  Invoke-Check "adopter-backend-tests" $true {
    & $go test ./examples/delivery-board/backend -count=1
  }
} finally {
  Pop-Location
}

$requiredFailures = @($checks | Where-Object { $_.required -and -not $_.passed })
$result = [pscustomobject]@{
  project = "delivery-board"
  projectDirectory = $projectRoot
  checkedAt = [DateTime]::UtcNow.ToString("o")
  passed = ($requiredFailures.Count -eq 0)
  checks = @($checks)
}
$json = $result | ConvertTo-Json -Depth 6
$json

if (-not [string]::IsNullOrWhiteSpace($Output)) {
  $outputPath = [System.IO.Path]::GetFullPath($Output)
  $parent = Split-Path -Parent $outputPath
  if ($parent) {
    New-Item -ItemType Directory -Path $parent -Force | Out-Null
  }
  $json | Set-Content -LiteralPath $outputPath -Encoding UTF8
}
if (-not $result.passed) {
  throw "Third-party adoption verification failed."
}

<#
.SYNOPSIS
Creates local distributable release packages for AI Development Kernel.

.DESCRIPTION
Builds versioned source, Windows runtime, and SDK zip packages under dist/.
The script also writes release-manifest.json, checksums.sha256, and
release-evidence.json. By default it runs the local release gates first.
#>

[CmdletBinding()]
param(
  [string]$Version = "",
  [string]$OutputRoot = "",
  [switch]$SkipVerification,
  [switch]$IncludeGoBenchmarks
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
  (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)

if ([string]::IsNullOrWhiteSpace($Version)) {
  $Version = (Get-Content -LiteralPath (Join-Path $repositoryRoot "contracts\VERSION") -Raw -Encoding UTF8).Trim()
}
if ([string]::IsNullOrWhiteSpace($Version)) {
  throw "Release version is empty."
}
if ([string]::IsNullOrWhiteSpace($OutputRoot)) {
  $OutputRoot = Join-Path $repositoryRoot "dist"
}

$goCandidates = @(
  (Join-Path $env:ProgramFiles "Go\bin\go.exe"),
  (Get-Command go.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue)
) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
$go = $goCandidates | Select-Object -First 1
if (-not $go) {
  throw "Go toolchain was not found."
}
$syftCandidates = @(
  (Get-Command syft.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue),
  (Get-Command syft -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue),
  "G:\DevTools\syft\syft.exe"
) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
$syft = $syftCandidates | Select-Object -First 1

function Invoke-ReleaseStep {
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
    [pscustomobject]@{
      id = $Id
      required = $Required
      status = "passed"
      passed = $true
      startedAt = $started.ToString("o")
      durationMs = [math]::Round($timer.Elapsed.TotalMilliseconds, 2)
      summary = if ([string]::IsNullOrWhiteSpace($outputText)) { "Step passed." } else { (($outputText -split "`r?`n")[-1]) }
    }
  } catch {
    $timer.Stop()
    [pscustomobject]@{
      id = $Id
      required = $Required
      status = "failed"
      passed = $false
      startedAt = $started.ToString("o")
      durationMs = [math]::Round($timer.Elapsed.TotalMilliseconds, 2)
      summary = $_.Exception.Message
    }
  }
}

function Copy-ReleaseItem {
  param(
    [string]$RelativePath,
    [string]$DestinationRoot
  )
  $source = Join-Path $repositoryRoot $RelativePath
  if (-not (Test-Path -LiteralPath $source)) {
    return
  }
  $destination = Join-Path $DestinationRoot $RelativePath
  $parent = Split-Path -Parent $destination
  if ($parent) {
    New-Item -ItemType Directory -Path $parent -Force | Out-Null
  }
  Copy-Item -LiteralPath $source -Destination $destination -Recurse -Force
}

function New-ZipFromDirectory {
  param(
    [string]$SourceDirectory,
    [string]$ZipPath
  )
  if (Test-Path -LiteralPath $ZipPath) {
    Remove-Item -LiteralPath $ZipPath -Force
  }
  Compress-Archive -Path (Join-Path $SourceDirectory "*") -DestinationPath $ZipPath -Force
}

$outputRootPath = [System.IO.Path]::GetFullPath($OutputRoot)
$releaseRoot = Join-Path $outputRootPath $Version
$stagingRoot = Join-Path $repositoryRoot "temp\_release-staging\$Version"
$evidenceRoot = Join-Path $releaseRoot "evidence"

New-Item -ItemType Directory -Path $releaseRoot -Force | Out-Null
if (Test-Path -LiteralPath $stagingRoot) {
  Remove-Item -LiteralPath $stagingRoot -Recurse -Force
}
New-Item -ItemType Directory -Path $stagingRoot -Force | Out-Null
New-Item -ItemType Directory -Path $evidenceRoot -Force | Out-Null

$steps = [System.Collections.Generic.List[object]]::new()

Push-Location $repositoryRoot
try {
  if (-not $SkipVerification) {
    $steps.Add((Invoke-ReleaseStep "sdk-release-compatibility" $true {
      & (Join-Path $repositoryRoot "scripts\ps1\verify-sdk-compatibility.ps1") -RequireAll
    }))
    $steps.Add((Invoke-ReleaseStep "third-party-adoption" $true {
      & (Join-Path $repositoryRoot "scripts\ps1\verify-third-party-adoption.ps1")
    }))
    $benchmarkOutput = Join-Path $evidenceRoot "local-benchmark.json"
    $steps.Add((Invoke-ReleaseStep "local-benchmark-readiness" $true {
      if ($IncludeGoBenchmarks) {
        & (Join-Path $repositoryRoot "scripts\ps1\run-local-benchmark.ps1") -Output $benchmarkOutput -IncludeGoBenchmarks
      } else {
        & (Join-Path $repositoryRoot "scripts\ps1\run-local-benchmark.ps1") -Output $benchmarkOutput
      }
    }))
    $redisOutput = Join-Path $evidenceRoot "redis-compatible-shared-state.json"
    $steps.Add((Invoke-ReleaseStep "redis-compatible-shared-state" $false {
      & (Join-Path $repositoryRoot "scripts\ps1\verify-redis-compatible-state.ps1") -Output $redisOutput
    }))
    $selfAdoptionOutput = Join-Path $evidenceRoot "kernel-self-adoption.json"
    $steps.Add((Invoke-ReleaseStep "kernel-self-adoption" $true {
      & (Join-Path $repositoryRoot "scripts\ps1\verify-kernel-self-adoption.ps1") -RequireAllSdk -Output $selfAdoptionOutput
    }))
    $steps.Add((Invoke-ReleaseStep "whitespace-check" $true {
      git diff --check
    }))
  }

  $binDir = Join-Path $stagingRoot "bin"
  New-Item -ItemType Directory -Path $binDir -Force | Out-Null
  $steps.Add((Invoke-ReleaseStep "build-kernel-cli-windows-amd64" $true {
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    & $go build -o (Join-Path $binDir "kernel.exe") ./cmd/kernel
  }))
  $steps.Add((Invoke-ReleaseStep "build-kernel-gateway-windows-amd64" $true {
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    & $go build -o (Join-Path $binDir "kernel-gateway.exe") ./cmd/kernel-gateway
  }))
} finally {
  Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
  Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue
  Pop-Location
}

$requiredFailures = @($steps | Where-Object { $_.required -and -not $_.passed })
if ($requiredFailures.Count -gt 0) {
  $failed = ($requiredFailures | ForEach-Object { $_.id }) -join ", "
  throw "Release packaging stopped because required steps failed: $failed"
}

$sourceStage = Join-Path $stagingRoot "source"
$runtimeStage = Join-Path $stagingRoot "runtime"
$sdkStage = Join-Path $stagingRoot "sdk"
New-Item -ItemType Directory -Path $sourceStage, $runtimeStage, $sdkStage -Force | Out-Null

$sourceItems = @(
  ".cnb.yml", ".editorconfig", ".gitignore", "AGENTS.md", "README.md", "go.mod",
  "ai-native-project.json", "kernel-host.json", "kernel-workflow.json", "project-map.json",
  "adapters", "ainative", "assets", "audit", "auth", "bridges", "cmd", "config",
  "console", "contracts", "delivery", "deploy", "docs", "examples", "kernel",
  "methodpack", "migration", "mission", "planner", "policy", "projectmodel",
  "ratelimit", "review", "scheduler", "scripts", "sdk", "skills", "taskcontext",
  "taskgraph", "taskrun", "verifier", "webhook"
)
foreach ($item in $sourceItems) {
  Copy-ReleaseItem $item $sourceStage
}

$runtimeItems = @(
  "README.md", "AGENTS.md", "ai-native-project.json", "kernel-host.json",
  "kernel-workflow.json", "project-map.json", "contracts", "docs", "deploy",
  "examples\adopter-scaffold\template", "examples\delivery-board", "examples\standalone-saas",
  "scripts\bat", "scripts\ps1\install-dotnet-sdk.ps1",
  "scripts\ps1\start-kernel-gateway.ps1", "scripts\ps1\stop-kernel-gateway.ps1",
  "scripts\ps1\start-delivery-board-demo.ps1", "scripts\ps1\stop-delivery-board-demo.ps1",
  "scripts\ps1\verify-contracts.ps1", "scripts\ps1\verify-kernel-self-adoption.ps1",
  "scripts\ps1\verify-sdk-compatibility.ps1", "scripts\ps1\verify-third-party-adoption.ps1",
  "scripts\ps1\run-local-benchmark.ps1", "scripts\ps1\verify-conformance.ps1",
  "scripts\ps1\verify-redis-compatible-state.ps1",
  "scripts\ps1\verify-release-environment.ps1"
)
foreach ($item in $runtimeItems) {
  Copy-ReleaseItem $item $runtimeStage
}
$runtimeBinDir = Join-Path $runtimeStage "bin"
New-Item -ItemType Directory -Path $runtimeBinDir -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $binDir "kernel.exe") -Destination (Join-Path $runtimeStage "bin\kernel.exe") -Force
Copy-Item -LiteralPath (Join-Path $binDir "kernel-gateway.exe") -Destination (Join-Path $runtimeStage "bin\kernel-gateway.exe") -Force

$sdkItems = @("README.md", "contracts\VERSION", "contracts\compatibility.json", "contracts\core", "contracts\openapi", "contracts\proto", "sdk", "docs\AI-Native-Development-Kernel-Release-Checklist.md", "docs\全AI原生开发架构发布清单.md")
foreach ($item in $sdkItems) {
  Copy-ReleaseItem $item $sdkStage
}

$sourceZip = Join-Path $releaseRoot "ai-development-kernel-$Version-source.zip"
$runtimeZip = Join-Path $releaseRoot "ai-development-kernel-$Version-windows-amd64.zip"
$sdkZip = Join-Path $releaseRoot "ai-development-kernel-$Version-sdk.zip"
New-ZipFromDirectory $sourceStage $sourceZip
New-ZipFromDirectory $runtimeStage $runtimeZip
New-ZipFromDirectory $sdkStage $sdkZip

$artifacts = @($sourceZip, $runtimeZip, $sdkZip)
$checksums = [System.Collections.Generic.List[string]]::new()
$artifactRecords = foreach ($artifact in $artifacts) {
  $hash = (Get-FileHash -LiteralPath $artifact -Algorithm SHA256).Hash.ToLowerInvariant()
  $checksums.Add("$hash  $(Split-Path -Leaf $artifact)")
  [pscustomobject]@{
    name = Split-Path -Leaf $artifact
    path = $artifact
    sha256 = $hash
    bytes = (Get-Item -LiteralPath $artifact).Length
  }
}
$checksumsPath = Join-Path $releaseRoot "checksums.sha256"
$checksums | Set-Content -LiteralPath $checksumsPath -Encoding UTF8

$sbomRecords = @()
if ($syft) {
  $sbomSource = Join-Path $releaseRoot "sbom-source.spdx.json"
  $sbomRuntime = Join-Path $releaseRoot "sbom-windows-amd64.spdx.json"
  $sbomSdk = Join-Path $releaseRoot "sbom-sdk.spdx.json"
  $steps.Add((Invoke-ReleaseStep "sbom-source" $false {
    & $syft dir:$sourceStage -o spdx-json=$sbomSource
  }))
  $steps.Add((Invoke-ReleaseStep "sbom-windows-amd64" $false {
    & $syft dir:$runtimeStage -o spdx-json=$sbomRuntime
  }))
  $steps.Add((Invoke-ReleaseStep "sbom-sdk" $false {
    & $syft dir:$sdkStage -o spdx-json=$sbomSdk
  }))
  foreach ($sbom in @($sbomSource, $sbomRuntime, $sbomSdk)) {
    if (Test-Path -LiteralPath $sbom -PathType Leaf) {
      $sbomRecords += [pscustomobject]@{
        name = Split-Path -Leaf $sbom
        path = $sbom
        sha256 = (Get-FileHash -LiteralPath $sbom -Algorithm SHA256).Hash.ToLowerInvariant()
        bytes = (Get-Item -LiteralPath $sbom).Length
      }
    }
  }
} else {
  $steps.Add([pscustomobject]@{
    id = "sbom"
    required = $false
    status = "blocked"
    passed = $false
    startedAt = [DateTime]::UtcNow.ToString("o")
    durationMs = 0
    summary = "Syft was not found; SBOM was not generated."
  })
}

$manifest = [pscustomobject]@{
  project = "ai-development-kernel"
  version = $Version
  contractVersion = $Version
  sdkPackageVersion = "0.3.0"
  createdAt = [DateTime]::UtcNow.ToString("o")
  packageScope = @("source", "windows-amd64-runtime", "multi-language-sdk")
  architectureBoundary = @{
    owns = @("contracts", "project-map", "host-capabilities", "mission", "taskgraph", "taskrun", "scheduler", "policy", "approval", "idempotency", "audit", "evidence", "verification", "sdk")
    doesNotOwn = @("model-inference", "agent-reasoning", "training", "adopter-domain-truth")
  }
  artifacts = @($artifactRecords)
  sbom = @($sbomRecords)
  evidence = @{
    releaseEvidence = "release-evidence.json"
    checksums = "checksums.sha256"
    localBenchmark = "evidence/local-benchmark.json"
    redisCompatibleSharedState = "evidence/redis-compatible-shared-state.json"
    selfAdoption = "evidence/kernel-self-adoption.json"
  }
  optionalProductionEvidence = @{
    environmentCheck = "pwsh .\scripts\ps1\verify-release-environment.ps1"
    conformanceCheck = "pwsh .\scripts\ps1\verify-conformance.ps1 -IncludeEnvironment"
    blockedItemsDoNotInvalidateLocalRelease = $true
  }
}
$manifestPath = Join-Path $releaseRoot "release-manifest.json"
$manifest | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $manifestPath -Encoding UTF8

$releaseEvidence = [pscustomobject]@{
  project = "ai-development-kernel"
  version = $Version
  checkedAt = [DateTime]::UtcNow.ToString("o")
  passed = ($requiredFailures.Count -eq 0)
  limitations = @(
    "Local release package only",
    "Does not claim production multi-node HA",
    "Does not include remote immutable audit notarization",
    "Does not prove external production adoption by an independent organization"
  )
  steps = @($steps)
  artifacts = @($artifactRecords)
  sbom = @($sbomRecords)
}
$evidencePath = Join-Path $releaseRoot "release-evidence.json"
$releaseEvidence | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $evidencePath -Encoding UTF8

[pscustomobject]@{
  project = "ai-development-kernel"
  version = $Version
  releaseRoot = $releaseRoot
  passed = $true
  artifacts = @($artifactRecords)
  manifest = $manifestPath
  checksums = $checksumsPath
  evidence = $evidencePath
} | ConvertTo-Json -Depth 8

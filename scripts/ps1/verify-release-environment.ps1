<#
.SYNOPSIS
Checks optional local release environment capabilities.

.DESCRIPTION
Reports whether this machine can run container, real Redis, SBOM, signing, and
remote release steps. Missing optional tooling is reported as blocked with a
remediation note instead of being treated as a conformance failure.
#>

[CmdletBinding()]
param(
  [string]$Output = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
  (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)
if ([string]::IsNullOrWhiteSpace($Output)) {
  $stamp = [DateTime]::UtcNow.ToString("yyyyMMddTHHmmssZ")
  $Output = Join-Path $repositoryRoot "evidence\runtime\release-environment-$stamp.json"
}

function Find-Tool {
  param(
    [string[]]$Names,
    [string[]]$ExtraPaths = @()
  )
  foreach ($name in $Names) {
    $command = Get-Command $name -ErrorAction SilentlyContinue
    if ($command -and $command.Source) {
      return $command.Source
    }
  }
  foreach ($path in $ExtraPaths) {
    if (-not [string]::IsNullOrWhiteSpace($path) -and (Test-Path -LiteralPath $path -PathType Leaf)) {
      return $path
    }
  }
  return ""
}

function New-Capability {
  param(
    [string]$Id,
    [string]$Status,
    [bool]$Passed,
    [string]$Summary,
    [string]$Tool = "",
    [string]$Remediation = ""
  )
  [pscustomobject]@{
    id = $Id
    required = $false
    status = $Status
    passed = $Passed
    tool = $Tool
    summary = $Summary
    remediation = $Remediation
  }
}

$capabilities = [System.Collections.Generic.List[object]]::new()

$docker = Find-Tool @("docker.exe", "docker")
if ($docker) {
  try {
    $version = (& $docker version --format "{{.Server.Version}}" 2>$null | Out-String).Trim()
    if ([string]::IsNullOrWhiteSpace($version)) {
      throw "Docker daemon is not reachable."
    }
    $capabilities.Add((New-Capability "container-build" "available" $true "Docker is available: $version" $docker ""))
  } catch {
    $capabilities.Add((New-Capability "container-build" "blocked" $false "Docker CLI is installed but daemon is not reachable." $docker "Start Docker Desktop or a compatible Docker daemon."))
  }
} else {
  $capabilities.Add((New-Capability "container-build" "blocked" $false "Docker CLI is not installed." "" "Install Docker Desktop or provide a compatible Docker daemon before claiming container release verification."))
}

$redisServer = Find-Tool @("redis-server.exe", "redis-server") @("G:\DevTools\redis\redis-server.exe")
$redisCli = Find-Tool @("redis-cli.exe", "redis-cli") @("G:\DevTools\redis\redis-cli.exe")
$garnetServer = Find-Tool @("garnet-server.exe", "garnet-server") @("G:\DevTools\dotnet-tools\garnet-server.exe", "G:\DevTools\garnet\garnet-server.exe")
if ($redisServer -or $redisCli) {
  $capabilities.Add((New-Capability "real-redis-validation" "available" $true "Redis tooling is available." (($redisServer, $redisCli | Where-Object { $_ }) -join "; ") "Run a real Redis-backed multi-process validation before claiming production shared-state evidence."))
} elseif ($garnetServer) {
  try {
    $redisCheck = (& (Join-Path $repositoryRoot "scripts\ps1\verify-redis-compatible-state.ps1") -GarnetPath $garnetServer 2>&1 | Out-String).Trim()
    if ($LASTEXITCODE -ne 0) {
      throw "Redis-compatible validation failed."
    }
    $capabilities.Add((New-Capability "real-redis-validation" "available" $true "Garnet Redis-compatible shared-state validation passed." $garnetServer "This proves local Redis-compatible Lua/CAS validation, not production cluster HA."))
  } catch {
    $capabilities.Add((New-Capability "real-redis-validation" "blocked" $false "Garnet is installed, but Redis-compatible shared-state validation failed." $garnetServer "Run scripts/ps1/verify-redis-compatible-state.ps1 and inspect evidence/runtime/garnet logs."))
  }
} else {
  $capabilities.Add((New-Capability "real-redis-validation" "blocked" $false "Redis/Garnet server tooling is not installed." "" "Install Redis, Valkey, Garnet, Docker Redis, or provide a managed Redis-compatible endpoint for real shared-state validation."))
}

$syft = Find-Tool @("syft.exe", "syft") @("G:\DevTools\syft\syft.exe")
if ($syft) {
  $capabilities.Add((New-Capability "sbom" "available" $true "SBOM tool is available." $syft "Generate SBOM for source/runtime packages during formal release."))
} else {
  $capabilities.Add((New-Capability "sbom" "blocked" $false "SBOM tool is not installed." "" "Install Syft or an equivalent SBOM generator before claiming formal SBOM release evidence."))
}

$cosign = Find-Tool @("cosign.exe", "cosign") @("G:\DevTools\cosign\cosign.exe")
$gpg = Find-Tool @("gpg.exe", "gpg") @("C:\Program Files\Git\usr\bin\gpg.exe", "G:\DevTools\gpg\gpg.exe")
if ($cosign) {
  try {
    $null = (& $cosign version 2>&1 | Out-String).Trim()
    if ($LASTEXITCODE -ne 0) {
      throw "cosign version failed."
    }
    $capabilities.Add((New-Capability "artifact-signing" "available" $true "Cosign artifact signing tool is available." $cosign "Use a controlled signing key; do not use ad hoc local keys for public release claims."))
  } catch {
    if ($gpg) {
      $capabilities.Add((New-Capability "artifact-signing" "available" $true "GPG artifact signing tool is available; Cosign is present but not runnable." $gpg "Use a controlled signing key; do not use ad hoc local keys for public release claims."))
    } else {
      $capabilities.Add((New-Capability "artifact-signing" "blocked" $false "Cosign exists but is not runnable, and GPG was not found." $cosign "Install Cosign or GPG and configure a controlled signing key before claiming signed release artifacts."))
    }
  }
} elseif ($gpg) {
  $capabilities.Add((New-Capability "artifact-signing" "available" $true "GPG artifact signing tool is available." $gpg "Use a controlled signing key; do not use ad hoc local keys for public release claims."))
} else {
  $capabilities.Add((New-Capability "artifact-signing" "blocked" $false "Cosign/GPG signing tool is not installed." "" "Install Cosign or GPG and configure a controlled signing key before claiming signed release artifacts."))
}

$remoteOutput = (git -C $repositoryRoot remote -v 2>$null | Out-String).Trim()
if ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrWhiteSpace($remoteOutput)) {
  $capabilities.Add((New-Capability "remote-publish" "available" $true "Git remote is configured." "git" "Push only after exact-file staging and release approval."))
} else {
  $capabilities.Add((New-Capability "remote-publish" "blocked" $false "No Git remote is configured." "git" "Configure a real remote before claiming remote release publication."))
}

$blocked = @($capabilities | Where-Object { $_.status -eq "blocked" })
$result = [pscustomobject]@{
  project = "ai-development-kernel"
  checkedAt = [DateTime]::UtcNow.ToString("o")
  passed = ($blocked.Count -eq 0)
  scope = "optional-release-environment"
  note = "Blocked optional capabilities do not invalidate local conformance or local release packages."
  capabilities = @($capabilities)
}
$json = $result | ConvertTo-Json -Depth 6
$json

$outputPath = [System.IO.Path]::GetFullPath($Output)
$parent = Split-Path -Parent $outputPath
if ($parent) {
  New-Item -ItemType Directory -Path $parent -Force | Out-Null
}
$json | Set-Content -LiteralPath $outputPath -Encoding UTF8

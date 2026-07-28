<#
.SYNOPSIS
Build a read-only health and relationship index for the AI Development Federation.

.DESCRIPTION
Reads the registered Kernel, methodology, AI-OS, and GERP projects without
modifying them. Produces a JSON status record and Markdown report inside this
Kernel repository. It does not create source links, copy code, stage changes,
or run target-project builds.

.PARAMETER Verify
Return a non-zero exit code when a registered project or required marker is
missing. Default mode records the report and returns success for visibility.

.PARAMETER ConfigPath
Path to the federation project registry. Defaults to config/federation-projects.json.

.PARAMETER OutputDirectory
Directory for generated reports. Defaults to evidence/federation.

.EXAMPLE
pwsh .\scripts\ps1\sync-federation.ps1

.EXAMPLE
pwsh .\scripts\ps1\sync-federation.ps1 -Verify
#>

[CmdletBinding()]
param(
    [switch]$Verify,
    [string]$ConfigPath = "",
    [string]$OutputDirectory = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$repositoryRoot = [System.IO.Path]::GetFullPath($repositoryRoot)
if ([string]::IsNullOrWhiteSpace($ConfigPath)) {
    $ConfigPath = Join-Path $repositoryRoot "config\federation-projects.json"
}
if ([string]::IsNullOrWhiteSpace($OutputDirectory)) {
    $OutputDirectory = Join-Path $repositoryRoot "evidence\federation"
}

if (-not (Test-Path -LiteralPath $ConfigPath -PathType Leaf)) {
    throw "Federation registry was not found: $ConfigPath"
}

$config = Get-Content -LiteralPath $ConfigPath -Raw -Encoding UTF8 | ConvertFrom-Json
$generatedAt = (Get-Date).ToUniversalTime().ToString("o")
$records = @()

foreach ($project in $config.projects) {
    $sourceGitRoot = [string]$project.sourceGitRoot
    $runtimeRoot = [string]$project.runtimeRoot
    if ($sourceGitRoot -eq ".") {
        $sourceGitRoot = $repositoryRoot
    }
    if ($runtimeRoot -eq ".") {
        $runtimeRoot = $repositoryRoot
    }
    $sourceExists = Test-Path -LiteralPath $sourceGitRoot -PathType Container
    $runtimeExists = Test-Path -LiteralPath $runtimeRoot -PathType Container
    $missingMarkers = @()
    $git = $null

    if ($runtimeExists) {
        foreach ($marker in @($project.requiredMarkers)) {
            if (-not (Test-Path -LiteralPath (Join-Path $runtimeRoot $marker))) {
                $missingMarkers += $marker
            }
        }
    }

    if ($sourceExists) {
        $gitMetadata = Join-Path $sourceGitRoot ".git"
        if (Test-Path -LiteralPath $gitMetadata) {
            $topLevelOutput = @(& git -C $sourceGitRoot rev-parse --show-toplevel 2>$null)
            $topLevel = (($topLevelOutput -join [Environment]::NewLine).Trim())
            $resolvedProjectPath = [System.IO.Path]::GetFullPath($sourceGitRoot)
            $resolvedTopLevel = if ([string]::IsNullOrWhiteSpace($topLevel)) {
                ""
            } else {
                [System.IO.Path]::GetFullPath($topLevel)
            }
            if ($resolvedTopLevel -eq $resolvedProjectPath) {
                $branchOutput = @(& git -C $sourceGitRoot branch --show-current 2>$null)
                $headOutput = @(& git -C $sourceGitRoot rev-parse --short HEAD 2>$null)
                $statusLines = @(& git -C $sourceGitRoot status --porcelain 2>$null)
                $git = [ordered]@{
                    branch = (($branchOutput -join [Environment]::NewLine).Trim())
                    head = (($headOutput -join [Environment]::NewLine).Trim())
                    dirtyCount = $statusLines.Count
                }
            } else {
                $git = [ordered]@{
                    boundaryError = "Git root does not match registered sourceGitRoot"
                }
            }
        }
    }

    $status = if (-not $sourceExists -or -not $runtimeExists) {
        "missing"
    } elseif ($missingMarkers.Count -gt 0) {
        "incomplete"
    } else {
        "ready"
    }

    $records += [pscustomobject][ordered]@{
        id = [string]$project.id
        name = [string]$project.name
        role = [string]$project.role
        sourceGitRoot = $sourceGitRoot
        runtimeRoot = $runtimeRoot
        status = $status
        requiredMarkers = @($project.requiredMarkers)
        missingMarkers = $missingMarkers
        git = $git
    }
}

New-Item -ItemType Directory -Force -Path $OutputDirectory | Out-Null
$safeTimestamp = (Get-Date).ToString("yyyyMMdd_HHmmss")
$jsonPath = Join-Path $OutputDirectory "federation-status-$safeTimestamp.json"
$reportPath = Join-Path $OutputDirectory "federation-status-$safeTimestamp.md"
$latestJsonPath = Join-Path $OutputDirectory "latest.json"
$latestReportPath = Join-Path $OutputDirectory "latest.md"

$result = [pscustomobject][ordered]@{
    schemaVersion = [string]$config.schemaVersion
    federation = $config.federation
    generatedAt = $generatedAt
    mode = "read-only-index"
    projects = $records
}

$result | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $jsonPath -Encoding UTF8
$result | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $latestJsonPath -Encoding UTF8

$lines = @(
    "# AI Development Federation Status",
    "",
    "- Generated: $generatedAt",
    "- Mode: read-only index",
    "- Safety: target projects are not modified by this script.",
    "",
    "| Project | Role | Status | Git | Missing markers |",
    "| --- | --- | --- | --- | --- |"
)

foreach ($record in $records) {
    $gitText = if ($null -eq $record.git) {
        "not a Git repository"
    } elseif ($record.git.Contains("boundaryError")) {
        $record.git.boundaryError
    } else {
        "branch=$($record.git.branch), head=$($record.git.head), dirty=$($record.git.dirtyCount)"
    }
    $missingText = if ($record.missingMarkers.Count -eq 0) {
        "none"
    } else {
        $record.missingMarkers -join ", "
    }
    $lines += "| $($record.name) | $($record.role) | $($record.status) | $gitText | $missingText |"
}

$lines += @(
    "",
    "## Federation Boundaries",
    "",
    "- Kernel owns neutral command, policy, audit, evidence, and verification contracts.",
    "- Methodology owns rules and skills.",
    "- AI-OS owns agent/runtime/model/learning truth.",
    "- GERP owns ERP domain and production business truth.",
    "- Cross-project work is read-only until a target project receives an explicit scoped change request."
)

$lines | Set-Content -LiteralPath $reportPath -Encoding UTF8
$lines | Set-Content -LiteralPath $latestReportPath -Encoding UTF8

$invalid = @($records | Where-Object { $_.status -ne "ready" })
Write-Host "Federation index written:" -ForegroundColor Green
Write-Host "  JSON: $jsonPath"
Write-Host "  Report: $reportPath"
foreach ($record in $records) {
    $color = if ($record.status -eq "ready") { "Green" } else { "Yellow" }
    Write-Host "  [$($record.status)] $($record.id): source=$($record.sourceGitRoot); runtime=$($record.runtimeRoot)" -ForegroundColor $color
}

if ($Verify -and $invalid.Count -gt 0) {
    Write-Error "Federation verification failed for: $($invalid.id -join ', ')"
    exit 1
}

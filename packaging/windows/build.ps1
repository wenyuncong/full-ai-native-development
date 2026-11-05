<#
.SYNOPSIS
Build the AI Development Kernel gateway as a single self-contained Windows
EXE with the governance console SPA embedded (go:embed, build tag spa_embed).

.DESCRIPTION
Idempotent and repeatable. Locates the Go toolchain, resolves the repository
root relative to this script, and produces kernel-gateway.exe under -OutputDir.
No repository source files are modified; only the output binary is written.

.PARAMETER OutputDir
Directory that receives kernel-gateway.exe. Defaults to packaging/build next
to this script.

.PARAMETER Port
Not used at build time; accepted so callers can pass the same parameters to a
one-liner. Kept for documentation symmetry.

.EXAMPLE
pwsh -File packaging/windows/build.ps1
pwsh -File packaging/windows/build.ps1 -OutputDir E:\out
#>

[CmdletBinding()]
param(
    [string]$OutputDir = "",
    [int]$Port = 8088
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

# packaging/windows/build.ps1 -> repo root is two levels up.
$scriptDir = $PSScriptRoot
$repoRoot = [System.IO.Path]::GetFullPath((Join-Path $scriptDir "..\.."))

if ([string]::IsNullOrWhiteSpace($OutputDir)) {
    $OutputDir = Join-Path $scriptDir "..\build"
}
$OutputDir = [System.IO.Path]::GetFullPath($OutputDir)
New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null

# Locate Go toolchain (no hard-coded absolute path; probe PATH and Program Files).
$goCandidates = @(
    (Get-Command go.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue),
    (Join-Path ${env:ProgramFiles} "Go\bin\go.exe"),
    (Join-Path ${env:ProgramFiles(x86)} "Go\bin\go.exe")
) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
$go = $goCandidates | Select-Object -First 1
if (-not $go) {
    throw "Go toolchain not found. Install Go or put go.exe on PATH."
}

# The embedded SPA build requires console-spa/dist to exist (it is committed /
# produced by the frontend build). Fail fast with a clear message if absent.
$spaDist = Join-Path $repoRoot "console-spa\dist\index.html"
if (-not (Test-Path -LiteralPath $spaDist -PathType Leaf)) {
    throw "console-spa/dist/index.html not found. Build the frontend (npm run build in console-spa) before packaging."
}

$versionPath = Join-Path $repoRoot "contracts\VERSION"
$version = "0.0.0"
if (Test-Path -LiteralPath $versionPath -PathType Leaf) {
    $version = (Get-Content -LiteralPath $versionPath -Raw -Encoding UTF8).Trim()
}

$outputExe = Join-Path $OutputDir "kernel-gateway.exe"
if (Test-Path -LiteralPath $outputExe -PathType Leaf) {
    Remove-Item -LiteralPath $outputExe -Force
}

Push-Location $repoRoot
try {
    & $go version
    $buildArgs = @(
        "build",
        "-tags", "spa_embed",
        "-trimpath",
        "-ldflags", "-s -w -X main.packageVersion=$version",
        "-o", $outputExe,
        "./cmd/kernel-gateway"
    )
    & $go @buildArgs
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed with exit code $LASTEXITCODE"
    }
} finally {
    Pop-Location
}

if (-not (Test-Path -LiteralPath $outputExe -PathType Leaf)) {
    throw "Build finished but output EXE was not found: $outputExe"
}
$size = (Get-Item -LiteralPath $outputExe).Length
Write-Host "BUILD OK: $outputExe ($size bytes, version $version)" -ForegroundColor Green
[pscustomobject]@{
    exe = $outputExe
    bytes = $size
    version = $version
    port = $Port
} | ConvertTo-Json -Compress

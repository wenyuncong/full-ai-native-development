<#
.SYNOPSIS
Build and start the AI Development Kernel gateway.

.DESCRIPTION
Builds the local Go gateway, starts it on port 8088, waits for /healthz,
and optionally opens the embedded governance console. External bridges are
disabled unless explicitly configured.

.PARAMETER Foreground
Run the gateway in the current PowerShell window.

.PARAMETER Check
Validate the Go toolchain and port without starting.

.PARAMETER NoBrowser
Do not open the embedded governance console after a successful background start.

.PARAMETER AIOSBaseUrl
Optional explicit AI-OS runtime URL. When supplied, enables AI-OS read-only
bridges for this process only.

.PARAMETER HostManifest
One or more explicit independent Host manifest files. A manifest declares
capabilities for governance visibility; it does not create adapters or bypass
policy.
#>

[CmdletBinding()]
param(
    [switch]$Foreground,
    [switch]$Check,
    [switch]$NoBrowser,
    [string]$AIOSBaseUrl = "",
    [string[]]$HostManifest = @()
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
    throw "Go toolchain was not found. Install Go or add go.exe to PATH."
}

$port = 8088
$consoleUrl = "http://127.0.0.1:$port/console/"
$healthUrl = "http://127.0.0.1:$port/healthz"
$dataDirectory = Join-Path $repositoryRoot "data"
$binaryDirectory = Join-Path $repositoryRoot "bin"
$binaryPath = Join-Path $binaryDirectory "ai-development-kernel-gateway.exe"
$stdoutPath = Join-Path $dataDirectory "gateway.stdout.log"
$stderrPath = Join-Path $dataDirectory "gateway.stderr.log"

function Get-PortOwner {
    $connection = Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if (-not $connection) {
        return $null
    }
    return Get-Process -Id $connection.OwningProcess -ErrorAction SilentlyContinue
}

function Test-Health {
    try {
        $response = Invoke-RestMethod -Uri $healthUrl -TimeoutSec 2 -ErrorAction Stop
        return $response.status -eq "ok"
    } catch {
        return $false
    }
}

$portOwner = Get-PortOwner
if ($portOwner) {
    if (Test-Health) {
        Write-Host "Kernel gateway is already running: $consoleUrl" -ForegroundColor Green
        if (-not $NoBrowser -and -not $Check) {
            Start-Process $consoleUrl
        }
        exit 0
    }
    throw "Port $port is already used by $($portOwner.ProcessName) (PID $($portOwner.Id)). Stop it or choose another port."
}

& $go version
Write-Host "Kernel port: $port" -ForegroundColor Cyan
if ([string]::IsNullOrWhiteSpace($AIOSBaseUrl)) {
    Write-Host "External bridges: disabled by default" -ForegroundColor Cyan
} else {
    Write-Host "AI-OS read-only bridge: explicitly enabled for $AIOSBaseUrl" -ForegroundColor Cyan
}
if ($HostManifest.Count -gt 0) {
    foreach ($manifestPath in $HostManifest) {
        if ([string]::IsNullOrWhiteSpace($manifestPath) -or -not (Test-Path -LiteralPath $manifestPath -PathType Leaf)) {
            throw "Host manifest was not found: $manifestPath"
        }
    }
    Write-Host "Explicit Host manifests: $($HostManifest.Count)" -ForegroundColor Cyan
}

if ($Check) {
    Write-Host "Startup checks passed." -ForegroundColor Green
    exit 0
}

New-Item -ItemType Directory -Force -Path $dataDirectory, $binaryDirectory | Out-Null
Push-Location $repositoryRoot
try {
    & $go build -o $binaryPath ./cmd/kernel-gateway
    if ($LASTEXITCODE -ne 0) {
        throw "Gateway build failed."
    }
} finally {
    Pop-Location
}

$environment = @{
    AI_KERNEL_AUDIT_PATH = (Join-Path $dataDirectory "audit.jsonl")
}
if (-not [string]::IsNullOrWhiteSpace($AIOSBaseUrl)) {
    $environment.AI_KERNEL_AIOS_BASE_URL = $AIOSBaseUrl.Trim()
}
if ($HostManifest.Count -gt 0) {
    $environment.AI_KERNEL_HOST_MANIFESTS = (($HostManifest | ForEach-Object {
        [System.IO.Path]::GetFullPath($_)
    }) -join [System.IO.Path]::PathSeparator)
}

if ($Foreground) {
    $environment.GetEnumerator() | ForEach-Object { Set-Item -Path "Env:$($_.Key)" -Value $_.Value }
    Write-Host "Gateway is starting in this window. Console: $consoleUrl" -ForegroundColor Green
    & $binaryPath
    exit $LASTEXITCODE
}

$process = Start-Process `
    -FilePath $binaryPath `
    -WorkingDirectory $repositoryRoot `
    -Environment $environment `
    -RedirectStandardOutput $stdoutPath `
    -RedirectStandardError $stderrPath `
    -WindowStyle Hidden `
    -PassThru

for ($attempt = 0; $attempt -lt 20; $attempt++) {
    Start-Sleep -Milliseconds 500
    if (Test-Health) {
        Write-Host "Kernel gateway started (PID $($process.Id))." -ForegroundColor Green
        Write-Host "Console: $consoleUrl" -ForegroundColor Green
        Write-Host "Logs: $stdoutPath" -ForegroundColor DarkGray
        if (-not $NoBrowser) {
            Start-Process $consoleUrl
        }
        exit 0
    }
    if ($process.HasExited) {
        $errorText = if (Test-Path -LiteralPath $stderrPath) {
            Get-Content -LiteralPath $stderrPath -Raw
        } else {
            ""
        }
        throw "Gateway exited before health check. $errorText"
    }
}

Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
throw "Gateway did not become healthy. Check $stderrPath"

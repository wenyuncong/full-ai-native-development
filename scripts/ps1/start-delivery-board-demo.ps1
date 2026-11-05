<#
.SYNOPSIS
Starts the independent Delivery Board front-end and back-end demo.

.DESCRIPTION
Starts Kernel with the Demo's explicit Host, Project Map, and read-only
workspace status. Then starts the Demo backend on port 8090. The Demo frontend
only calls its own backend; the backend calls Kernel through the Go SDK.

.PARAMETER Check
Checks the Go toolchain and Demo contracts without starting processes.

.PARAMETER NoBrowser
Does not open the Delivery Board page after startup.
#>

[CmdletBinding()]
param(
    [switch]$Check,
    [switch]$NoBrowser
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
    (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)
$demoRoot = Join-Path $repositoryRoot "examples\delivery-board"
$kernelStart = Join-Path $repositoryRoot "scripts\ps1\start-kernel-gateway.ps1"
$kernelStop = Join-Path $repositoryRoot "scripts\ps1\stop-kernel-gateway.ps1"
$goCandidates = @(
    (Join-Path $env:ProgramFiles "Go\bin\go.exe"),
    (Get-Command go.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue)
) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
$go = $goCandidates | Select-Object -First 1
if (-not $go) {
    throw "Go toolchain was not found. Install Go or add go.exe to PATH."
}

$demoUrl = "http://127.0.0.1:8090/"
$demoHealthUrl = "http://127.0.0.1:8090/api/status"
$dataDirectory = Join-Path $repositoryRoot "data\delivery-board"
$binaryPath = Join-Path $dataDirectory "delivery-board-demo.exe"
$stdoutPath = Join-Path $dataDirectory "stdout.log"
$stderrPath = Join-Path $dataDirectory "stderr.log"
$assetRegistry = Join-Path $repositoryRoot "config\sources.local.json"
if (-not (Test-Path -LiteralPath $assetRegistry -PathType Leaf)) {
    $assetRegistry = Join-Path $repositoryRoot "examples\assets\sources.example.json"
}

function Get-PortOwner([int]$Port) {
    $connection = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if (-not $connection) {
        return $null
    }
    return Get-Process -Id $connection.OwningProcess -ErrorAction SilentlyContinue
}

function Test-DemoHealth {
    try {
        $response = Invoke-RestMethod -Uri $demoHealthUrl -TimeoutSec 2 -ErrorAction Stop
        return $response.service -eq "ready"
    } catch {
        return $false
    }
}

foreach ($requiredPath in @(
    (Join-Path $demoRoot "ai-native-project.json"),
    (Join-Path $demoRoot "project-map.json"),
    (Join-Path $demoRoot "host-manifest.json"),
    (Join-Path $demoRoot "kernel-status.json"),
    (Join-Path $demoRoot "workflow.json"),
    (Join-Path $demoRoot "missions\delivery-board-readiness.json"),
    (Join-Path $demoRoot "taskgraphs\delivery-board-readiness.json")
)) {
    if (-not (Test-Path -LiteralPath $requiredPath -PathType Leaf)) {
        throw "Delivery Board Demo file was not found: $requiredPath"
    }
}

& $go version
Push-Location $repositoryRoot
try {
    & $go run ./cmd/kernel validate $demoRoot
    if ($LASTEXITCODE -ne 0) {
        throw "Delivery Board Host and Workflow validation failed."
    }
    & $go run ./cmd/kernel validate-project-map (Join-Path $demoRoot "project-map.json")
    if ($LASTEXITCODE -ne 0) {
        throw "Delivery Board Project Map validation failed."
    }
    & $go run ./cmd/kernel verify-ai-native $demoRoot
    if ($LASTEXITCODE -ne 0) {
        throw "Delivery Board AI-native project verification failed."
    }
    & $go run ./cmd/kernel validate-mission (Join-Path $demoRoot "missions\delivery-board-readiness.json")
    if ($LASTEXITCODE -ne 0) {
        throw "Delivery Board Mission validation failed."
    }
    & $go run ./cmd/kernel validate-taskgraph (Join-Path $demoRoot "taskgraphs\delivery-board-readiness.json")
    if ($LASTEXITCODE -ne 0) {
        throw "Delivery Board TaskGraph validation failed."
    }
} finally {
    Pop-Location
}

if ($Check) {
    Write-Host "Delivery Board Demo checks passed." -ForegroundColor Green
    exit 0
}

$portOwner = Get-PortOwner 8090
if ($portOwner) {
    if (Test-DemoHealth) {
        Write-Host "Delivery Board Demo is already running: $demoUrl" -ForegroundColor Green
        if (-not $NoBrowser) {
            Start-Process $demoUrl
        }
        exit 0
    }
    throw "Port 8090 is already used by $($portOwner.ProcessName) (PID $($portOwner.Id))."
}

& $kernelStop
& $kernelStart `
    -NoBrowser `
    -HostManifest (Join-Path $demoRoot "host-manifest.json") `
    -StandaloneSaaSRoot $demoRoot `
    -ProjectMap (Join-Path $demoRoot "project-map.json") `
    -AssetRegistry $assetRegistry
if ($LASTEXITCODE -ne 0) {
    throw "Kernel gateway startup failed for the Delivery Board Demo."
}

New-Item -ItemType Directory -Force -Path $dataDirectory | Out-Null
Push-Location $repositoryRoot
try {
    & $go build -o $binaryPath ./examples/delivery-board/backend
    if ($LASTEXITCODE -ne 0) {
        throw "Delivery Board backend build failed."
    }
} finally {
    Pop-Location
}

$environment = @{
    DELIVERY_BOARD_ROOT = $demoRoot
    DELIVERY_BOARD_ADDR = "127.0.0.1:8090"
    AI_KERNEL_URL = "http://127.0.0.1:8088"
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
    if (Test-DemoHealth) {
        Write-Host "Delivery Board Demo started (PID $($process.Id))." -ForegroundColor Green
        Write-Host "Demo: $demoUrl" -ForegroundColor Green
        if (-not $NoBrowser) {
            Start-Process $demoUrl
        }
        exit 0
    }
    if ($process.HasExited) {
        $errorText = if (Test-Path -LiteralPath $stderrPath) {
            Get-Content -LiteralPath $stderrPath -Raw
        } else {
            ""
        }
        throw "Delivery Board backend exited before health check. $errorText"
    }
}

Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
throw "Delivery Board Demo did not become healthy. Check $stderrPath"

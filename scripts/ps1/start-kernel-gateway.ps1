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

.PARAMETER AIOSBridgeToken
Optional explicit token for the bounded AI-OS safe-action bridge. It is only
used when AIOSBaseUrl is also supplied and is never written to audit evidence.

.PARAMETER HostManifest
One or more explicit independent Host manifest files. A manifest declares
capabilities for governance visibility; it does not create adapters or bypass
policy.

.PARAMETER StandaloneSaaSRoot
Optional root of an independent SaaS adopter. The built-in read-only example
adapter only reads its kernel-status.json file.

.PARAMETER OADemoBaseUrl
Optional explicit OA demo domain-service URL. It enables the OA demo Bridge;
the OA backend retains leave-request and approval truth.

.PARAMETER AuthMode
Optional identity mode: development (default) or static-bearer. Static bearer
requires AuthToken, AuthSubject, AuthTenantId, and AuthRoles.

.PARAMETER PolicyFile
Optional explicit JSON policy file. It must govern every active command.

.PARAMETER AuditHmacSecret
Optional local HMAC secret for audit-chain signatures.

.PARAMETER WebhookUrl
Optional execution-evidence Webhook destination. It requires WebhookHmacSecret.

.PARAMETER ProjectMap
Optional explicit Project Map JSON. The Studio and AI context endpoint read the
same map; it is the project-level source of truth.

.PARAMETER AssetRegistry
Optional explicit source registry. It loads rules and skills from external,
read-only source projects and never copies their content into this repository.

.PARAMETER MethodologyRoot
Optional explicit root for the read-only enterprise methodology source declared
by AssetRegistry.

.PARAMETER AIOSRoot
Optional explicit root for the read-only AI-OS runtime source declared by
AssetRegistry.
#>

[CmdletBinding()]
param(
    [switch]$Foreground,
    [switch]$Check,
    [switch]$NoBrowser,
    [string]$AIOSBaseUrl = "",
    [string]$AIOSBridgeToken = "",
    [string[]]$HostManifest = @(),
    [string]$StandaloneSaaSRoot = "",
    [string]$OADemoBaseUrl = "",
    [ValidateSet("development", "static-bearer")]
    [string]$AuthMode = "development",
    [string]$AuthToken = "",
    [string]$AuthSubject = "",
    [string]$AuthTenantId = "",
    [string]$AuthRoles = "",
    [string]$PolicyFile = "",
    [string]$AuditHmacSecret = "",
    [string]$WebhookUrl = "",
    [string]$WebhookHmacSecret = "",
    [string]$ProjectMap = "",
    [string]$AssetRegistry = "",
    [string]$MethodologyRoot = "",
    [string]$AIOSRoot = ""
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
$auditPath = Join-Path $dataDirectory "audit.jsonl"
$auditAnchorPath = Join-Path $dataDirectory "audit-anchors.jsonl"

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
    if (-not [string]::IsNullOrWhiteSpace($AIOSBridgeToken)) {
        Write-Host "AI-OS safe-action bridge: explicitly enabled" -ForegroundColor Cyan
    } else {
        Write-Host "AI-OS safe-action bridge: disabled without bridge token" -ForegroundColor DarkYellow
    }
}
if (-not [string]::IsNullOrWhiteSpace($AIOSBridgeToken) -and [string]::IsNullOrWhiteSpace($AIOSBaseUrl)) {
    throw "AIOSBridgeToken requires AIOSBaseUrl."
}
if ($HostManifest.Count -gt 0) {
    foreach ($manifestPath in $HostManifest) {
        if ([string]::IsNullOrWhiteSpace($manifestPath) -or -not (Test-Path -LiteralPath $manifestPath -PathType Leaf)) {
            throw "Host manifest was not found: $manifestPath"
        }
    }
    Write-Host "Explicit Host manifests: $($HostManifest.Count)" -ForegroundColor Cyan
}
if (-not [string]::IsNullOrWhiteSpace($StandaloneSaaSRoot)) {
    if (-not (Test-Path -LiteralPath $StandaloneSaaSRoot -PathType Container)) {
        throw "Standalone SaaS root was not found: $StandaloneSaaSRoot"
    }
    Write-Host "Standalone SaaS read-only adapter: enabled" -ForegroundColor Cyan
}
if (-not [string]::IsNullOrWhiteSpace($OADemoBaseUrl)) {
    Write-Host "OA demo Bridge: explicitly enabled for $OADemoBaseUrl" -ForegroundColor Cyan
}
if ($AuthMode -eq "static-bearer") {
    if ([string]::IsNullOrWhiteSpace($AuthToken) -or [string]::IsNullOrWhiteSpace($AuthSubject) -or
        [string]::IsNullOrWhiteSpace($AuthTenantId) -or [string]::IsNullOrWhiteSpace($AuthRoles)) {
        throw "Static bearer authentication requires AuthToken, AuthSubject, AuthTenantId, and AuthRoles."
    }
    Write-Host "Gateway identity: static bearer" -ForegroundColor Cyan
}
if (-not [string]::IsNullOrWhiteSpace($PolicyFile) -and -not (Test-Path -LiteralPath $PolicyFile -PathType Leaf)) {
    throw "Policy file was not found: $PolicyFile"
}
if (([string]::IsNullOrWhiteSpace($WebhookUrl)) -ne ([string]::IsNullOrWhiteSpace($WebhookHmacSecret))) {
    throw "WebhookUrl and WebhookHmacSecret must be supplied together."
}
if (-not [string]::IsNullOrWhiteSpace($ProjectMap) -and -not (Test-Path -LiteralPath $ProjectMap -PathType Leaf)) {
    throw "Project Map was not found: $ProjectMap"
}
if (-not [string]::IsNullOrWhiteSpace($AssetRegistry) -and -not (Test-Path -LiteralPath $AssetRegistry -PathType Leaf)) {
    throw "Asset registry was not found: $AssetRegistry"
}
if (-not [string]::IsNullOrWhiteSpace($MethodologyRoot) -and -not (Test-Path -LiteralPath $MethodologyRoot -PathType Container)) {
    throw "Methodology root was not found: $MethodologyRoot"
}
if (-not [string]::IsNullOrWhiteSpace($AIOSRoot) -and -not (Test-Path -LiteralPath $AIOSRoot -PathType Container)) {
    throw "AI-OS root was not found: $AIOSRoot"
}
if (-not [string]::IsNullOrWhiteSpace($AuditHmacSecret)) {
    # A signed chain must not silently adopt pre-signature records.
    $auditPath = Join-Path $dataDirectory "audit-signed.jsonl"
    $auditAnchorPath = Join-Path $dataDirectory "audit-signed-anchors.jsonl"
    Write-Host "Audit chain: signed local journal" -ForegroundColor Cyan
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
    AI_KERNEL_AUDIT_PATH = $auditPath
    AI_KERNEL_AUDIT_ANCHOR_PATH = $auditAnchorPath
    AI_KERNEL_AUTH_MODE = $AuthMode
}
if (-not [string]::IsNullOrWhiteSpace($AIOSBaseUrl)) {
    $environment.AI_KERNEL_AIOS_BASE_URL = $AIOSBaseUrl.Trim()
}
if (-not [string]::IsNullOrWhiteSpace($AIOSBridgeToken)) {
    $environment.AI_KERNEL_AIOS_BRIDGE_TOKEN = $AIOSBridgeToken
}
if ($HostManifest.Count -gt 0) {
    $environment.AI_KERNEL_HOST_MANIFESTS = (($HostManifest | ForEach-Object {
        [System.IO.Path]::GetFullPath($_)
    }) -join [System.IO.Path]::PathSeparator)
}
if (-not [string]::IsNullOrWhiteSpace($StandaloneSaaSRoot)) {
    $environment.AI_KERNEL_STANDALONE_SAAS_ROOT = [System.IO.Path]::GetFullPath($StandaloneSaaSRoot)
}
if (-not [string]::IsNullOrWhiteSpace($OADemoBaseUrl)) {
    $environment.AI_KERNEL_OA_DEMO_BASE_URL = $OADemoBaseUrl.Trim()
}
if ($AuthMode -eq "static-bearer") {
    $environment.AI_KERNEL_AUTH_TOKEN = $AuthToken
    $environment.AI_KERNEL_AUTH_SUBJECT = $AuthSubject
    $environment.AI_KERNEL_AUTH_TENANT_ID = $AuthTenantId
    $environment.AI_KERNEL_AUTH_ROLES = $AuthRoles
}
if (-not [string]::IsNullOrWhiteSpace($PolicyFile)) {
    $environment.AI_KERNEL_POLICY_FILE = [System.IO.Path]::GetFullPath($PolicyFile)
}
if (-not [string]::IsNullOrWhiteSpace($AuditHmacSecret)) {
    $environment.AI_KERNEL_AUDIT_HMAC_SECRET = $AuditHmacSecret
}
if (-not [string]::IsNullOrWhiteSpace($WebhookUrl)) {
    $environment.AI_KERNEL_WEBHOOK_URL = $WebhookUrl
    $environment.AI_KERNEL_WEBHOOK_HMAC_SECRET = $WebhookHmacSecret
}
if (-not [string]::IsNullOrWhiteSpace($ProjectMap)) {
    $environment.AI_KERNEL_PROJECT_MAP = [System.IO.Path]::GetFullPath($ProjectMap)
}
if (-not [string]::IsNullOrWhiteSpace($AssetRegistry)) {
    $environment.AI_KERNEL_ASSET_REGISTRY = [System.IO.Path]::GetFullPath($AssetRegistry)
}
if (-not [string]::IsNullOrWhiteSpace($MethodologyRoot)) {
    $environment.AI_KERNEL_METHODOLOGY_ROOT = [System.IO.Path]::GetFullPath($MethodologyRoot)
}
if (-not [string]::IsNullOrWhiteSpace($AIOSRoot)) {
    $environment.AI_KERNEL_AIOS_ROOT = [System.IO.Path]::GetFullPath($AIOSRoot)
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
    $listener = Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
        Where-Object { $_.OwningProcess -eq $process.Id } |
        Select-Object -First 1
    if ($listener -and (Test-Health)) {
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

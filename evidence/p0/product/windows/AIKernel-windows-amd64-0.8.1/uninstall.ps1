<#
.SYNOPSIS
Uninstall the AI Development Kernel gateway on Windows.

.DESCRIPTION
Idempotent. Stops and unregisters the scheduled task, removes the install
directory (binary + launcher). By default the data directory is PRESERVED so
audit history and state are not lost. Use -PurgeData to delete it too.

.PARAMETER InstallDir
Must match the install. Defaults to C:\Program Files\AIKernel.

.PARAMETER DataDir
Default C:\ProgramData\AIKernel\data. Only removed with -PurgeData.

.PARAMETER ServiceName
Defaults to AIKernelGateway.

.PARAMETER PurgeData
Also delete the data directory (audit log, state, logs).

.EXAMPLE
pwsh -File packaging/windows/uninstall.ps1
pwsh -File packaging/windows/uninstall.ps1 -InstallDir E:\tmp\ai-kernel -DataDir E:\tmp\ai-kernel-data -PurgeData
#>

[CmdletBinding()]
param(
    [string]$InstallDir = (Join-Path ${env:ProgramFiles} "AIKernel"),
    [string]$DataDir = (Join-Path $env:ProgramData "AIKernel\data"),
    [string]$ServiceName = "AIKernelGateway",
    [switch]$PurgeData
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$InstallDir = [System.IO.Path]::GetFullPath($InstallDir)
$DataDir = [System.IO.Path]::GetFullPath($DataDir)

# 1. Stop + unregister scheduled task.
$existing = Get-ScheduledTask -TaskName $ServiceName -ErrorAction SilentlyContinue
if ($existing) {
    Stop-ScheduledTask -TaskName $ServiceName -ErrorAction SilentlyContinue
    Unregister-ScheduledTask -TaskName $ServiceName -Confirm:$false -ErrorAction SilentlyContinue
    Write-Host "Scheduled task '$ServiceName' unregistered." -ForegroundColor Green
} else {
    Write-Host "Scheduled task '$ServiceName' not found (already absent)." -ForegroundColor DarkGray
}

# 2. Best-effort kill of any orphan gateway process started from this InstallDir.
Get-Process -Name "kernel-gateway" -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.ToLowerInvariant().StartsWith($InstallDir.ToLowerInvariant()) } |
    ForEach-Object {
        Write-Host "Stopping orphan gateway PID $($_.Id)."
        Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue
    }

# 3. Remove install dir.
if (Test-Path -LiteralPath $InstallDir) {
    Remove-Item -LiteralPath $InstallDir -Recurse -Force
    Write-Host "Removed install dir: $InstallDir" -ForegroundColor Green
} else {
    Write-Host "Install dir absent: $InstallDir" -ForegroundColor DarkGray
}

# 4. Remove data dir only if requested.
if ($PurgeData -and (Test-Path -LiteralPath $DataDir)) {
    Remove-Item -LiteralPath $DataDir -Recurse -Force
    Write-Host "Purged data dir: $DataDir" -ForegroundColor Yellow
} elseif (Test-Path -LiteralPath $DataDir) {
    Write-Host "Data dir preserved: $DataDir (use -PurgeData to delete)." -ForegroundColor Cyan
}

Write-Host "UNINSTALL COMPLETE." -ForegroundColor Green

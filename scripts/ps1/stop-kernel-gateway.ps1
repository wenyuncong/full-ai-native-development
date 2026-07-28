<#
.SYNOPSIS
Stop the AI Development Kernel gateway listening on port 8088.
#>

[CmdletBinding()]
param()

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$port = 8088
$connection = Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
    Select-Object -First 1
if (-not $connection) {
    Write-Host "Kernel gateway is not running on port $port."
    exit 0
}

$process = Get-Process -Id $connection.OwningProcess -ErrorAction Stop
Stop-Process -Id $process.Id -Force
Write-Host "Stopped $($process.ProcessName) (PID $($process.Id)) on port $port." -ForegroundColor Green

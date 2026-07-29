[CmdletBinding()]
param()

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$connection = Get-NetTCPConnection -LocalPort 8090 -State Listen -ErrorAction SilentlyContinue |
    Select-Object -First 1
if (-not $connection) {
    Write-Host "Delivery Board Demo is not running on port 8090." -ForegroundColor Yellow
    exit 0
}

$process = Get-Process -Id $connection.OwningProcess -ErrorAction SilentlyContinue
Stop-Process -Id $connection.OwningProcess -Force
Write-Host "Stopped Delivery Board Demo process $($process.ProcessName) (PID $($connection.OwningProcess))." -ForegroundColor Green

<#
.SYNOPSIS
Installs or locates the .NET SDK used by SDK compatibility verification.

.DESCRIPTION
Uses Microsoft's dotnet-install.ps1 to install the .NET SDK into a caller-owned
directory. The default avoids the system drive because this workspace often has
very little free space on C:. The script also persists DOTNET_ROOT and user PATH
so future shells can discover dotnet.exe.
#>

[CmdletBinding()]
param(
  [string]$Channel = "8.0",
  [string]$InstallDir = "G:\DevTools\dotnet8",
  [switch]$SkipInstall
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Add-UserPath {
  param([string]$Directory)
  $userPath = [Environment]::GetEnvironmentVariable("PATH", "User")
  $entries = @()
  if (-not [string]::IsNullOrWhiteSpace($userPath)) {
    $entries = @($userPath -split ";" | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
  }
  if ($entries -notcontains $Directory) {
    $entries += $Directory
    [Environment]::SetEnvironmentVariable("PATH", ($entries -join ";"), "User")
  }
}

$resolvedInstallDir = [System.IO.Path]::GetFullPath($InstallDir)
$dotnet = Join-Path $resolvedInstallDir "dotnet.exe"

if (-not (Test-Path -LiteralPath $dotnet -PathType Leaf)) {
  if ($SkipInstall) {
    throw "dotnet.exe was not found at $dotnet"
  }
  New-Item -ItemType Directory -Force -Path $resolvedInstallDir | Out-Null
  $scriptPath = Join-Path $env:TEMP "dotnet-install.ps1"
  if (-not (Test-Path -LiteralPath $scriptPath -PathType Leaf)) {
    Invoke-WebRequest -Uri "https://dot.net/v1/dotnet-install.ps1" -OutFile $scriptPath
  }
  & $scriptPath -Channel $Channel -InstallDir $resolvedInstallDir -Architecture x64
}

if (-not (Test-Path -LiteralPath $dotnet -PathType Leaf)) {
  throw "dotnet.exe was not installed at $dotnet"
}

[Environment]::SetEnvironmentVariable("DOTNET_ROOT", $resolvedInstallDir, "User")
Add-UserPath $resolvedInstallDir
$env:DOTNET_ROOT = $resolvedInstallDir
if (($env:PATH -split ";") -notcontains $resolvedInstallDir) {
  $env:PATH = $env:PATH + ";" + $resolvedInstallDir
}

$info = & $dotnet --info | Out-String
[pscustomobject]@{
  dotnet = $dotnet
  channel = $Channel
  installDir = $resolvedInstallDir
  installed = $true
  info = ($info -split "`r?`n" | Where-Object { $_ -match "Version:|Base Path:|RID:" } | Select-Object -First 6)
} | ConvertTo-Json -Depth 4

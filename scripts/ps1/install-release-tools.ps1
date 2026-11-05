<#
.SYNOPSIS
Installs optional local release tools under G:\DevTools.

.DESCRIPTION
Downloads portable Syft and Cosign packages when the network allows it, and
installs Microsoft Garnet as a Redis-compatible .NET tool under G:\DevTools.
The script avoids system directories. Docker is not installed here because
Windows Docker verification may require Hyper-V/WSL, administrator setup,
services, and a reboot.
#>

[CmdletBinding()]
param(
  [string]$ToolsRoot = "G:\DevTools"
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$downloadRoot = Join-Path $ToolsRoot "downloads"
New-Item -ItemType Directory -Path $ToolsRoot, $downloadRoot -Force | Out-Null

function Save-ToolFile {
  param(
    [string]$Url,
    [string]$Output
  )
  & curl.exe -L --retry 3 --connect-timeout 20 --max-time 180 -o $Output $Url
  if ($LASTEXITCODE -ne 0) {
    throw "curl failed with exit code $LASTEXITCODE"
  }
}

$results = [System.Collections.Generic.List[object]]::new()

try {
  $syftDir = Join-Path $ToolsRoot "syft"
  New-Item -ItemType Directory -Path $syftDir -Force | Out-Null
  $syftZip = Join-Path $downloadRoot "syft_1.51.0_windows_amd64.zip"
  Save-ToolFile "https://github.com/anchore/syft/releases/download/v1.51.0/syft_1.51.0_windows_amd64.zip" $syftZip
  Expand-Archive -LiteralPath $syftZip -DestinationPath $syftDir -Force
  $results.Add([pscustomobject]@{ id = "syft"; status = "installed"; path = Join-Path $syftDir "syft.exe" })
} catch {
  $results.Add([pscustomobject]@{ id = "syft"; status = "blocked"; summary = $_.Exception.Message })
}

try {
  $cosignDir = Join-Path $ToolsRoot "cosign"
  New-Item -ItemType Directory -Path $cosignDir -Force | Out-Null
  $cosignExe = Join-Path $cosignDir "cosign.exe"
  Save-ToolFile "https://github.com/sigstore/cosign/releases/download/v3.1.3/cosign-windows-amd64.exe" $cosignExe
  $results.Add([pscustomobject]@{ id = "cosign"; status = "installed"; path = $cosignExe })
} catch {
  $results.Add([pscustomobject]@{ id = "cosign"; status = "blocked"; summary = $_.Exception.Message })
}

try {
  $dotnetCandidates = @(
    (Join-Path $env:DOTNET_ROOT "dotnet.exe"),
    "G:\DevTools\dotnet8\dotnet.exe",
    (Get-Command dotnet.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue)
  ) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
  $dotnet = $dotnetCandidates | Select-Object -First 1
  if (-not $dotnet) {
    throw ".NET SDK was not found."
  }
  $toolPath = Join-Path $ToolsRoot "dotnet-tools"
  New-Item -ItemType Directory -Path $toolPath -Force | Out-Null
  & $dotnet tool install garnet-server --tool-path $toolPath --version 2.1.3 --add-source https://api.nuget.org/v3/index.json
  if ($LASTEXITCODE -ne 0) {
    throw "dotnet tool install failed with exit code $LASTEXITCODE"
  }
  $results.Add([pscustomobject]@{ id = "garnet"; status = "installed"; path = Join-Path $toolPath "garnet-server.exe" })
} catch {
  $results.Add([pscustomobject]@{ id = "garnet"; status = "blocked"; summary = $_.Exception.Message })
}

[pscustomobject]@{
  toolsRoot = $ToolsRoot
  checkedAt = [DateTime]::UtcNow.ToString("o")
  results = @($results)
} | ConvertTo-Json -Depth 5

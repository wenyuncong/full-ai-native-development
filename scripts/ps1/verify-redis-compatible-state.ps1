<#
.SYNOPSIS
Runs real Redis-compatible shared-state validation against Garnet or Redis.

.DESCRIPTION
Starts a local Garnet server when no address is supplied, then runs the
Kernel shared-state integration test against the real Redis protocol endpoint.
#>

[CmdletBinding()]
param(
  [string]$Address = "",
  [string]$GarnetPath = "",
  [int]$Port = 6381,
  [string]$Output = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
  (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)
if ([string]::IsNullOrWhiteSpace($Output)) {
  $stamp = [DateTime]::UtcNow.ToString("yyyyMMddTHHmmssZ")
  $Output = Join-Path $repositoryRoot "evidence\runtime\redis-compatible-$stamp.json"
}

$goCandidates = @(
  (Join-Path $env:ProgramFiles "Go\bin\go.exe"),
  (Get-Command go.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue),
  (Get-Command go -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue)
) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
$go = $goCandidates | Select-Object -First 1
if (-not $go) {
  throw "Go toolchain was not found."
}

$startedProcess = $null
$serverKind = "external"
if ([string]::IsNullOrWhiteSpace($Address)) {
  if ([string]::IsNullOrWhiteSpace($GarnetPath)) {
    $garnetCandidates = @(
      (Get-Command garnet-server.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue),
      (Get-Command garnet-server -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue),
      "G:\DevTools\dotnet-tools\garnet-server.exe"
    ) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) }
    $GarnetPath = $garnetCandidates | Select-Object -First 1
  }
  if ([string]::IsNullOrWhiteSpace($GarnetPath)) {
    throw "Garnet was not found and no Redis-compatible address was supplied."
  }
  $Address = "127.0.0.1:$Port"
  $serverKind = "garnet"
  $logPath = Join-Path $repositoryRoot "evidence\runtime\garnet-$Port.out.log"
  $errorLogPath = Join-Path $repositoryRoot "evidence\runtime\garnet-$Port.err.log"
  New-Item -ItemType Directory -Path (Split-Path -Parent $logPath) -Force | Out-Null
  $startedProcess = Start-Process -FilePath $GarnetPath `
    -ArgumentList @("--bind", "127.0.0.1", "--port", "$Port", "--memory", "128m", "--index", "16m", "--lua", "--lua-transaction-mode") `
    -RedirectStandardOutput $logPath `
    -RedirectStandardError $errorLogPath `
    -WindowStyle Hidden `
    -PassThru
  $deadline = [DateTime]::UtcNow.AddSeconds(20)
  do {
    try {
      $client = [System.Net.Sockets.TcpClient]::new()
      $connectTask = $client.ConnectAsync("127.0.0.1", $Port)
      if ($connectTask.Wait(500) -and $client.Connected) {
        $client.Close()
        break
      }
      $client.Close()
    } catch {
      Start-Sleep -Milliseconds 250
    }
    if ($startedProcess.HasExited) {
      throw "Garnet exited before accepting connections. See $logPath"
    }
  } while ([DateTime]::UtcNow -lt $deadline)
}

$started = [DateTime]::UtcNow
$timer = [System.Diagnostics.Stopwatch]::StartNew()
$passed = $false
$summary = ""
try {
  Push-Location $repositoryRoot
  try {
    $env:AI_KERNEL_REAL_REDIS_ADDRESS = $Address
    $env:AI_KERNEL_REAL_REDIS_KEY_PREFIX = "test:real-redis:" + [guid]::NewGuid().ToString("N")
    $outputText = (& $go test ./kernel/sharedstate -run TestRealRedisCompatibleSharedState -count=1 2>&1 | Out-String).Trim()
    if ($LASTEXITCODE -ne 0) {
      throw $outputText
    }
    $passed = $true
    $summary = if ([string]::IsNullOrWhiteSpace($outputText)) { "Redis-compatible shared-state validation passed." } else { (($outputText -split "`r?`n")[-1]) }
  } finally {
    Remove-Item Env:\AI_KERNEL_REAL_REDIS_ADDRESS -ErrorAction SilentlyContinue
    Remove-Item Env:\AI_KERNEL_REAL_REDIS_KEY_PREFIX -ErrorAction SilentlyContinue
    Pop-Location
  }
} catch {
  $summary = $_.Exception.Message
} finally {
  $timer.Stop()
  if ($startedProcess -and -not $startedProcess.HasExited) {
    Stop-Process -Id $startedProcess.Id -Force
  }
}

$result = [pscustomobject]@{
  project = "ai-development-kernel"
  checkedAt = [DateTime]::UtcNow.ToString("o")
  passed = $passed
  serverKind = $serverKind
  address = $Address
  startedAt = $started.ToString("o")
  durationMs = [math]::Round($timer.Elapsed.TotalMilliseconds, 2)
  summary = $summary
}
$json = $result | ConvertTo-Json -Depth 5
$json

$outputPath = [System.IO.Path]::GetFullPath($Output)
$parent = Split-Path -Parent $outputPath
if ($parent) {
  New-Item -ItemType Directory -Path $parent -Force | Out-Null
}
$json | Set-Content -LiteralPath $outputPath -Encoding UTF8

if (-not $passed) {
  throw "Redis-compatible shared-state validation failed."
}

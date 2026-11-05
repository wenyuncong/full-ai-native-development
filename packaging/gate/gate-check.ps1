<#
.SYNOPSIS
  kernel-gate: fail-closed audit gate (PowerShell).

.DESCRIPTION
  Proves the kernel gateway audit chain is online and valid before a commit,
  push, or CI build. Exits 0 only when the chain is valid; otherwise exits 1
  with a reason on stderr. Never silently skips.

  Environment:
    AI_KERNEL_GATEWAY_URL   default http://127.0.0.1:8088
    AI_KERNEL_BEARER_TOKEN  optional bearer token
    AI_KERNEL_GATE_ALLOW_INSECURE=1  escape hatch (warns)

  Exit codes:
    0  proceed
    1  block (invalid chain / unreachable / unhealthy)
#>
param(
  [string]$Tag = "gate"
)

$ErrorActionPreference = "Stop"
$gatewayUrl = $env:AI_KERNEL_GATEWAY_URL
if ([string]::IsNullOrWhiteSpace($gatewayUrl)) { $gatewayUrl = "http://127.0.0.1:8088" }

function Fail($msg) {
  [Console]::Error.WriteLine("kernel-gate[$Tag]: $msg")
  exit 1
}

if ($env:AI_KERNEL_GATE_ALLOW_INSECURE -eq "1") {
  [Console]::Error.WriteLine("kernel-gate[$Tag]: WARNING AI_KERNEL_GATE_ALLOW_INSECURE=1 set, bypassing audit gate")
  exit 0
}

# Preferred: kernel CLI gives a single canonical verdict.
$kernel = Get-Command kernel.exe -ErrorAction SilentlyContinue
if (-not $kernel) { $kernel = Get-Command kernel -ErrorAction SilentlyContinue }
if ($kernel) {
  $out = & $kernel.Source check-audit $gatewayUrl 2>&1
  if ($LASTEXITCODE -eq 0) {
    Write-Output "kernel-gate[$Tag]: $out"
    exit 0
  } else {
    Fail "kernel check-audit failed: $out"
  }
}

# Fallback: direct HTTP probe.
try {
  Invoke-RestMethod -Uri "$gatewayUrl/healthz" -TimeoutSec 5 | Out-Null
} catch {
  Fail "gateway unreachable at $gatewayUrl (no /healthz); start kernel-gateway or set AI_KERNEL_GATEWAY_URL"
}

$headers = @{}
if (-not [string]::IsNullOrWhiteSpace($env:AI_KERNEL_BEARER_TOKEN)) {
  $headers["Authorization"] = "Bearer $($env:AI_KERNEL_BEARER_TOKEN)"
}

try {
  $chain = Invoke-RestMethod -Uri "$gatewayUrl/v1/audit/chain" -Headers $headers -TimeoutSec 5
} catch {
  Fail "cannot read audit chain from $gatewayUrl/v1/audit/chain: $($_.Exception.Message)"
}

if (-not $chain.enabled -or -not $chain.valid) {
  Fail ("audit chain NOT valid (enabled={0} valid={1}); fix the chain before committing" -f $chain.enabled, $chain.valid)
}

Write-Output "kernel-gate[$Tag]: audit chain valid against $gatewayUrl"
exit 0

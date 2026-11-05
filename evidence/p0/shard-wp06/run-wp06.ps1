<#
.SYNOPSIS
  WP0-6 网关模式验证编排脚本：从当前源码构建网关、在专用端口启动、
  用三个外部客户端（原始 HTTP 契约 / 已发布 Python SDK / MCP JSON-RPC）
  各完成一次受治理调用，留存完整请求/响应日志，产出 result.json 与
  证据页截图。

.PARAMETER Port
  网关监听端口，默认 18090（避开 WP0-4 的 18088/18089、AI-OS 8000、
  被无关二进制占用的 8088）。

.PARAMETER KeepGateway
  调试用：结束时不停止网关。默认结束即停止本次启动的网关进程。

.EXAMPLE
  pwsh -File evidence\p0\shard-wp06\run-wp06.ps1
  pwsh -File evidence\p0\shard-wp06\run-wp06.ps1 -Port 18091
#>

[CmdletBinding()]
param(
  [int]$Port = 18090,
  [switch]$KeepGateway
)

$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$repoRoot = (Resolve-Path (Join-Path $here "..\..\..")).Path
$runDir = Join-Path $here "run"
$logsDir = Join-Path $here "logs"
New-Item -ItemType Directory -Force -Path $runDir, $logsDir | Out-Null

# ---- Go 工具链（按 hint：直接用 go1.26 二进制，GOTOOLCHAIN=local） ----
$env:GOPATH = Join-Path $repoRoot ".gopath"
$env:GOCACHE = Join-Path $repoRoot ".gocache"
$env:GOPROXY = "https://goproxy.cn,direct"
$env:GOTOOLCHAIN = "local"
$go = Join-Path $env:GOPATH "pkg\mod\golang.org\toolchain@v0.0.1-go1.26.0.windows-amd64\bin\go.exe"
if (-not (Test-Path -LiteralPath $go)) { throw "Go 1.26 toolchain not found: $go" }

$gatewayExe = Join-Path $runDir "kernel-gateway-wp06.exe"
$gwBase = "http://127.0.0.1:$Port"
$gwOut = Join-Path $runDir "gateway.out.log"
$gwErr = Join-Path $runDir "gateway.err.log"
$auditPath = Join-Path $runDir "audit-wp06.jsonl"
$auditAnchor = Join-Path $runDir "audit-anchors-wp06.jsonl"

Write-Host "== WP0-6 网关模式验证 ==" -ForegroundColor Cyan
Write-Host "repoRoot : $repoRoot"
Write-Host "gateway  : $gwBase"
Write-Host "go       : $(& $go version)"

# ---- 端口占用预检（只认我们自己要启动的端口；已有在跑进程一律不碰） ----
$occupied = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue
if ($occupied) {
  $owner = Get-Process -Id $occupied[0].OwningProcess -ErrorAction SilentlyContinue
  throw "端口 $Port 已被占用（PID $($owner.Id) $($owner.ProcessName)），请换 -Port 或释放。"
}

# ---- 1) go build ./... 与 go vet ./...（留存日志） ----
Push-Location $repoRoot
try {
  Write-Host "`n== go build ./... ==" -ForegroundColor Cyan
  $buildOut = & $go build ./... 2>&1 | Out-String
  $buildExit = $LASTEXITCODE
  ($buildOut | Out-File -LiteralPath (Join-Path $logsDir "go-build.txt") -Encoding utf8)
  Write-Host "build exit=$buildExit"
  if ($buildExit -ne 0) { throw "go build ./... 失败：$buildOut" }

  Write-Host "== go vet ./... ==" -ForegroundColor Cyan
  $vetOut = & $go vet ./... 2>&1 | Out-String
  $vetExit = $LASTEXITCODE
  ($vetOut | Out-File -LiteralPath (Join-Path $logsDir "go-vet.txt") -Encoding utf8)
  Write-Host "vet exit=$vetExit"
  if ($vetExit -ne 0) { throw "go vet ./... 失败：$vetOut" }

  Write-Host "== 构建网关二进制 ==" -ForegroundColor Cyan
  & $go build -o $gatewayExe ./cmd/kernel-gateway 2>&1 | Out-String
  if ($LASTEXITCODE -ne 0) { throw "网关二进制构建失败" }
} finally {
  Pop-Location
}

# ---- 2) 启动网关（development 模式，不开任何外部 bridge，审计写本目录） ----
# 每次跑都从空白审计链开始，保证 chainSequence 从 1 开始、结果非回放。
foreach ($f in @($auditPath, $auditAnchor)) {
  if (Test-Path -LiteralPath $f) { Remove-Item -LiteralPath $f -Force }
}
$gwEnv = @{
  AI_KERNEL_LISTEN_ADDR        = "127.0.0.1:$Port"
  AI_KERNEL_AUTH_MODE          = "development"
  AI_KERNEL_AUDIT_PATH         = $auditPath
  AI_KERNEL_AUDIT_ANCHOR_PATH  = $auditAnchor
}
$gwProc = Start-Process -FilePath $gatewayExe `
  -WorkingDirectory $repoRoot `
  -Environment $gwEnv `
  -RedirectStandardOutput $gwOut `
  -RedirectStandardError $gwErr `
  -WindowStyle Hidden -PassThru
Write-Host "网关进程已启动 PID=$($gwProc.Id)" -ForegroundColor Green

# ---- 3) 等待 healthz ----
$healthy = $false
for ($i = 0; $i -lt 40; $i++) {
  Start-Sleep -Milliseconds 500
  if ($gwProc.HasExited) {
    Write-Host "网关提前退出，stderr：" -ForegroundColor Red
    Get-Content -LiteralPath $gwErr -Raw -ErrorAction SilentlyContinue
    throw "网关进程 exited"
  }
  try {
    $h = Invoke-RestMethod -Uri "$gwBase/healthz" -TimeoutSec 2 -ErrorAction Stop
    if ($h.status -eq "ok") { $healthy = $true; break }
  } catch { }
}
if (-not $healthy) { throw "healthz 在 20 秒内未就绪" }
Write-Host "healthz OK：$gwBase/healthz" -ForegroundColor Green

# ---- 4) 跑三个外部客户端 ----
$clients = @(
  @{ name = "http-contract"; script = "http_contract_client.py" },
  @{ name = "python-sdk";     script = "sdk_client.py" },
  @{ name = "mcp-jsonrpc";    script = "mcp_client.py" }
)
$summaries = @()
$env:KERNEL_BASE_URL = $gwBase  # 客户端只读这个变量 / --base-url

try {
  foreach ($c in $clients) {
    Write-Host "`n== 运行客户端 $($c.name) ==" -ForegroundColor Cyan
    $clientPath = Join-Path $here "clients\$($c.script)"
    $logPath = Join-Path $logsDir "client-$($c.name).log"
    $out = & python $clientPath --base-url $gwBase 2>&1 | Out-String
    $exit = $LASTEXITCODE
    ($out | Out-File -LiteralPath $logPath -Encoding utf8)
    Write-Host $out
    Write-Host "exit=$exit"

    # 解析 ---WP06-SUMMARY-JSON--- 之后的 JSON
    $summary = $null
    $marker = "---WP06-SUMMARY-JSON---"
    if ($out -match [regex]::Escape($marker)) {
      $jsonText = $out.Substring($out.IndexOf($marker) + $marker.Length).Trim()
      try { $summary = $jsonText | ConvertFrom-Json } catch { Write-Host "警告：$($c.name) 摘要 JSON 解析失败：$_" }
    }
    $summaries += [pscustomobject]@{
      name      = $c.name
      exitCode  = $exit
      logFile   = "logs/client-$($c.name).log"
      summary   = $summary
    }
    if ($exit -ne 0 -or -not $summary -or -not $summary.success) {
      Write-Host "客户端 $($c.name) 未成功" -ForegroundColor Red
    }
  }

  # ---- 5) 汇总 result.json ----
  $allOk = ($summaries | Where-Object { $_.exitCode -ne 0 -or -not $_.summary.success }).Count -eq 0
  $result = [ordered]@{
    workPackage   = "WP0-6 gateway-mode verification"
    runAtUtc      = (Get-Date).ToUniversalTime().ToString("o")
    gateway       = $gwBase
    port          = $Port
    authMode      = "development"
    goBuildExit   = $buildExit
    goVetExit     = $vetExit
    allPassed     = $allOk
    modes         = @(
      foreach ($s in $summaries) {
        $sm = $s.summary
        [ordered]@{
          name        = $s.name
          success     = [bool]($sm.success)
          httpStatus  = $sm.httpStatus
          command     = $sm.command
          evidence    = $sm.evidenceSummary
          logFile     = $s.logFile
        }
      }
    )
  }
  $resultPath = Join-Path $here "result.json"
  ($result | ConvertTo-Json -Depth 8 | Out-File -LiteralPath $resultPath -Encoding utf8)
  Write-Host "`nresult.json -> $resultPath" -ForegroundColor Green

  # ---- 6) 证据页 HTML ----
  $rows = ""
  foreach ($m in $result.modes) {
    $e = $m.evidence
    $color = if ($m.success) { "#1a7f37" } else { "#cf222e" }
    $rows += "<tr>
      <td><b>$($m.name)</b></td>
      <td style='color:$color'><b>$(if($m.success){'PASS'}else{'FAIL'})</b></td>
      <td>$($m.httpStatus)</td>
      <td><code>$($m.command)</code></td>
      <td><code>$($e.executionId)</code></td>
      <td>$($e.allowed)</td>
      <td>$($e.chainSequence)</td>
      <td><code>$($e.requestHash)</code></td>
      <td><code>$($e.resultHash)</code></td>
    </tr>"
  }
  $htmlPath = Join-Path $here "evidence.html"
  @"
<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
<title>WP0-6 网关模式验证证据</title>
<style>
body{font-family:'Segoe UI',Microsoft YaHei,sans-serif;margin:32px;color:#1f2328}
h1{font-size:22px} h2{font-size:16px;margin-top:24px}
table{border-collapse:collapse;width:100%;font-size:13px}
th,td{border:1px solid #d0d7de;padding:6px 10px;text-align:left;vertical-align:top}
th{background:#f6f8fa} code{font-family:Consolas,monospace;font-size:12px;color:#0550ae;word-break:break-all}
.meta{background:#f6f8fa;padding:10px 14px;border-radius:6px;font-size:13px}
</style></head><body>
<h1>WP0-6 网关模式验证证据</h1>
<div class="meta">
  运行时间(UTC)：$($result.runAtUtc)<br>
  网关地址：$($result.gateway)（端口 $($result.port)）<br>
  鉴权模式：$($result.authMode)（development 默认放行）<br>
  go build ./... 退出码：$($result.goBuildExit)；go vet ./... 退出码：$($result.goVetExit)<br>
  总体结论：<b>$(if($allOk){'全部通过 PASS'}else{'存在失败 FAIL'})</b>
</div>
<h2>三种接入方式的受治理调用结果</h2>
<table>
<tr><th>接入方式</th><th>结论</th><th>HTTP</th><th>命令</th><th>executionId</th>
<th>allowed</th><th>chainSeq</th><th>requestHash</th><th>resultHash</th></tr>
$rows
</table>
<h2>说明</h2>
<p>三种客户端均未硬编码网关地址，运行时仅通过环境变量 <code>KERNEL_BASE_URL</code>
或命令行参数 <code>--base-url</code> 指向同一网关；对不同端口零代码改动。
每个 executionId 对应网关审计链中的一条受治理记录，
requestHash / resultHash 为网关对请求与结果的哈希留痕。</p>
</body></html>
"@ | Out-File -LiteralPath $htmlPath -Encoding utf8
  Write-Host "evidence.html -> $htmlPath"

  # ---- 7) 无头 Chrome 截图 ----
  $chrome = "C:\Program Files\Google\Chrome\Application\chrome.exe"
  if (Test-Path -LiteralPath $chrome) {
    $shotPath = Join-Path $here "evidence.png"
    $fileUrl = "file:///$($htmlPath -replace '\\','/')"
    & $chrome --headless --disable-gpu --hide-scrollbars --window-size=1280,720 `
      --screenshot="$shotPath" "$fileUrl" 2>&1 | Out-Null
    Write-Host "evidence.png -> $shotPath"
  } else {
    Write-Host "警告：未找到 Chrome，跳过截图（$chrome）" -ForegroundColor Yellow
  }
} finally {
  # ---- 8) 停止本次启动的网关（绝不碰其他进程） ----
  if (-not $KeepGateway -and -not $gwProc.HasExited) {
    Stop-Process -Id $gwProc.Id -Force -ErrorAction SilentlyContinue
    Write-Host "`n网关 PID $($gwProc.Id) 已停止" -ForegroundColor DarkGray
  }
}

Write-Host "`n== 汇总 ==" -ForegroundColor Cyan
Write-Host ("全部通过: {0}" -f $allOk)
foreach ($s in $summaries) {
  $ok = ($s.exitCode -eq 0 -and $s.summary.success)
  Write-Host ("  {0,-16} exit={1} success={2}" -f $s.name, $s.exitCode, $ok)
}
if (-not $allOk) { exit 1 }

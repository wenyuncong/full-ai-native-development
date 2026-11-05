# 成品实弹闭环：真实 AI-OS 资源读/写/删，走默认拒绝→挑战→外部人审→确认执行→哈希链审计。
# 前置：网关 8088、外部端 8089、AI-OS 8000 均已启动。
$ErrorActionPreference = "Stop"
$gw = "http://127.0.0.1:8088"
$ext = "http://127.0.0.1:8089"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$readRoles = @("aios_reader", "developer")
$opRoles = @("aios_operator")
$script:seq = 0
$events = [System.Collections.Generic.List[object]]::new()

function Post-Json($url, $object) {
    $json = $object | ConvertTo-Json -Depth 10
    return Invoke-WebRequest -Uri $url -Method Post -ContentType "application/json; charset=utf-8" -Body $json -SkipHttpErrorCheck
}
function Add-Event($kind, $command, $http, $body, $note) {
    $events.Add([pscustomobject]@{ kind = $kind; command = $command; http = [int]$http; note = $note; body = $body }) | Out-Null
}
function Invoke-Read($command, $payload, $roles) {
    $script:seq++
    $idem = "product-{0:D2}-{1}" -f $script:seq, $command
    $envelope = [ordered]@{
        command = $command; idempotencyKey = $idem
        actor = @{ subject = "kernel-product-operator"; tenantId = "local-tenant"; roles = $roles }
        payload = $payload
    }
    $resp = Post-Json "$gw/v1/commands/execute" $envelope
    Add-Event "execute" $command $resp.StatusCode $resp.Content "idempotency=$idem"
    return @{ http = [int]$resp.StatusCode; body = ($resp.Content | ConvertFrom-Json); idem = $idem }
}
function Invoke-Gated($command, $payload, $risk, $evidenceSummary) {
    $script:seq++
    $idem = "product-{0:D2}-{1}" -f $script:seq, $command
    $baseEnvelope = [ordered]@{
        command = $command; idempotencyKey = $idem
        actor = @{ subject = "kernel-product-operator"; tenantId = "local-tenant"; roles = $opRoles }
        payload = $payload
    }
    # 1) 默认拒绝：无确认直接执行，必须被拦截
    $blocked = Post-Json "$gw/v1/commands/execute" $baseEnvelope
    Add-Event "blocked" $command $blocked.StatusCode $blocked.Content "默认拒绝：无确认引用"
    if ($blocked.StatusCode -eq 200) { throw "命令 $command 未被人审门禁拦截，违反默认拒绝" }
    # 2) 发挑战（网关签名推送外部端）
    $issueBody = [ordered]@{
        command = $command; payload = $payload; idempotencyKey = $idem
        riskLevel = $risk; requiredRole = "aios_operator"
        evidenceSummary = $evidenceSummary; ttlSeconds = 600
    }
    $issued = Post-Json "$gw/v1/review/challenges" $issueBody
    Add-Event "challenge-issued" $command $issued.StatusCode $issued.Content "外部签名推送"
    if ($issued.StatusCode -ne 201) { throw "挑战签发失败: $($issued.Content)" }
    $challengeId = ($issued.Content | ConvertFrom-Json).challenge.challengeId
    # 3) 外部人审批准（签名回调）
    $approval = Invoke-WebRequest -Uri "$ext/approve/$challengeId" -Method Post -SkipHttpErrorCheck
    Add-Event "external-approval" $command $approval.StatusCode $approval.Content "challenge=$challengeId"
    if ($approval.StatusCode -ne 200) { throw "外部批准回调失败: $($approval.Content)" }
    # 4) 带确认重新执行
    $confirmed = [ordered]@{}
    foreach ($k in $baseEnvelope.Keys) { $confirmed[$k] = $baseEnvelope[$k] }
    $confirmed.confirmation = @{ challengeId = $challengeId; approvedAt = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ") }
    $done = Post-Json "$gw/v1/commands/execute" $confirmed
    Add-Event "execute-approved" $command $done.StatusCode $done.Content "challenge=$challengeId"
    if ($done.StatusCode -ne 200) { throw "批准后执行失败: $($done.Content)" }
    return ($done.Content | ConvertFrom-Json)
}

$workDir = Join-Path $here "p0-workspace"
New-Item -ItemType Directory -Force -Path $workDir | Out-Null

# 读命令（基线）
Invoke-Read "aios.runtime.ready.read" @{} $readRoles | Out-Null
Invoke-Read "aios.chat-capabilities.read" @{} $readRoles | Out-Null
Invoke-Read "aios.workspace.projects.list" @{} $readRoles | Out-Null
Invoke-Read "aios.workspace.projects.list" @{} $readRoles | Out-Null

# 写：创建项目（L2）
$proj = Invoke-Gated "aios.workspace.project.create" @{ path = $workDir } "L2" "注册新工作区目录，影响项目目录治理，需 aios_operator 人审"
$projectId = $proj.result.project.id

# 读：项目创建后
Invoke-Read "aios.workspace.projects.list" @{} $readRoles | Out-Null
Invoke-Read "aios.workspace.project.files.list" @{ projectId = $projectId } $readRoles | Out-Null
Invoke-Read "aios.workspace.conversations.list" @{ projectId = $projectId } $readRoles | Out-Null

# 写：创建会话（L1）
$convIds = @()
for ($i = 1; $i -le 3; $i++) {
    $conv = Invoke-Gated "aios.workspace.conversation.create" @{ projectId = $projectId; title = "成品实弹会话 $i" } "L1" "新建项目会话，可逆，需 aios_operator 人审"
    $convIds += $conv.result.conversation.id
}

# 读：会话创建后
Invoke-Read "aios.workspace.conversations.list" @{ projectId = $projectId } $readRoles | Out-Null
Invoke-Read "aios.workspace.project.files.list" @{ projectId = $projectId } $readRoles | Out-Null

# 删：删两个会话（L2）
Invoke-Gated "aios.workspace.conversation.delete" @{ projectId = $projectId; conversationId = $convIds[0] } "L2" "删除会话记录，高影响，需 aios_operator 人审" | Out-Null
Invoke-Gated "aios.workspace.conversation.delete" @{ projectId = $projectId; conversationId = $convIds[1] } "L2" "删除会话记录，高影响，需 aios_operator 人审" | Out-Null

# 删：删项目（L2，级联清理）
Invoke-Gated "aios.workspace.project.delete" @{ projectId = $projectId } "L2" "注销项目并级联清理其会话，高影响，需 aios_operator 人审" | Out-Null

$events | ConvertTo-Json -Depth 8 | Out-File -LiteralPath (Join-Path $here "live-fire-events.json") -Encoding utf8

$executeCount = ($events | Where-Object { $_.kind -in "execute", "execute-approved" }).Count
$gatedCount = ($events | Where-Object { $_.kind -eq "blocked" }).Count
$allOk = ($events | Where-Object { $_.kind -in "execute", "execute-approved" } | Where-Object { $_.http -ne 200 }).Count -eq 0
$demoEcho = ($events | Where-Object { $_.command -like "*demo.echo*" }).Count
Write-Output "业务命令执行条数(含批准后): $executeCount"
Write-Output "受治理写删默认拒绝拦截次数: $gatedCount"
Write-Output "执行类全部 200: $allOk"
Write-Output "事件总数: $($events.Count)"
Write-Output "demo.echo 调用次数: $demoEcho"

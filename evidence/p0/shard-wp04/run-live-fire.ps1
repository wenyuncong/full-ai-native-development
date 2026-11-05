# WP0-4 实弹闭环：20 条真实业务命令（读/写/删），写删走外部人审门禁。
# 前置：网关 18088、外部端 18089、AI-OS 8000 均已启动。
$ErrorActionPreference = "Stop"
$gw = "http://127.0.0.1:18088"
$ext = "http://127.0.0.1:18089"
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
    $events.Add([pscustomobject]@{
        kind = $kind; command = $command; http = [int]$http; note = $note; body = $body
    }) | Out-Null
}

# 直接执行（读命令，或已带确认的写删）
function Invoke-Read($command, $payload, $roles, $confirmation) {
    $script:seq++
    $idem = "wp04-{0:D2}-{1}" -f $script:seq, $command
    $envelope = [ordered]@{
        command = $command; idempotencyKey = $idem
        actor = @{ subject = "kernel-p0-operator"; tenantId = "local-tenant"; roles = $roles }
        payload = $payload
    }
    if ($confirmation) { $envelope.confirmation = $confirmation }
    $resp = Post-Json "$gw/v1/commands/execute" $envelope
    $body = $resp.Content
    Add-Event "execute" $command $resp.StatusCode $body "idempotency=$idem"
    return @{ http = [int]$resp.StatusCode; body = ($body | ConvertFrom-Json); idem = $idem }
}

# 受治理写/删：先证默认拒绝 → 发挑战 → 外部签名批准 → 带确认执行
function Invoke-Gated($command, $payload, $risk, $evidenceSummary) {
    $script:seq++
    $idem = "wp04-{0:D2}-{1}" -f $script:seq, $command
    $baseEnvelope = [ordered]@{
        command = $command; idempotencyKey = $idem
        actor = @{ subject = "kernel-p0-operator"; tenantId = "local-tenant"; roles = $opRoles }
        payload = $payload
    }

    # 1) 无确认直接执行，必须被门禁拦截
    $blocked = Post-Json "$gw/v1/commands/execute" $baseEnvelope
    Add-Event "blocked" $command $blocked.StatusCode $blocked.Content "默认拒绝：无确认引用"
    if ($blocked.StatusCode -eq 200) { throw "命令 $command 未被人审门禁拦截，违反默认拒绝" }

    # 2) 发挑战（网关会签名推送外部端）
    $issueBody = [ordered]@{
        command = $command; payload = $payload; idempotencyKey = $idem
        riskLevel = $risk; requiredRole = "aios_operator"
        evidenceSummary = $evidenceSummary; ttlSeconds = 600
    }
    $issued = Post-Json "$gw/v1/review/challenges" $issueBody
    Add-Event "challenge-issued" $command $issued.StatusCode $issued.Content "外部签名推送"
    if ($issued.StatusCode -ne 201) { throw "挑战签发失败: $($issued.Content)" }
    $challengeId = ($issued.Content | ConvertFrom-Json).challenge.challengeId

    # 3) 外部人审批准（外部端向网关发签名回调）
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

# 准备真实目录（项目注册需要已存在目录）
$workDir = Join-Path $here "p0-workspace"
New-Item -ItemType Directory -Force -Path $workDir | Out-Null

# ============ 读命令 1-5（基线） ============
Invoke-Read "aios.runtime.ready.read" @{} $readRoles $null | Out-Null
Invoke-Read "aios.chat-capabilities.read" @{} $readRoles $null | Out-Null
Invoke-Read "doubao.capabilities.read" @{} $readRoles $null | Out-Null
Invoke-Read "aios.workspace.projects.list" @{} $readRoles $null | Out-Null
Invoke-Read "aios.workspace.projects.list" @{} $readRoles $null | Out-Null

# ============ 写命令 13（项目创建，L2） ============
$proj = Invoke-Gated "aios.workspace.project.create" @{ path = $workDir } "L2" "注册新工作区目录，影响项目目录治理，需 aios_operator 人审"
$projectId = $proj.result.project.id

# ============ 读命令 6-8（项目创建后） ============
Invoke-Read "aios.workspace.projects.list" @{} $readRoles $null | Out-Null
Invoke-Read "aios.workspace.project.files.list" @{ projectId = $projectId } $readRoles $null | Out-Null
Invoke-Read "aios.workspace.conversations.list" @{ projectId = $projectId } $readRoles $null | Out-Null

# ============ 写命令 14-17（四个会话，L1） ============
$convIds = @()
for ($i = 1; $i -le 4; $i++) {
    $conv = Invoke-Gated "aios.workspace.conversation.create" @{ projectId = $projectId; title = "P0 实弹会话 $i" } "L1" "新建项目会话，可逆，需 aios_operator 人审"
    $convIds += $conv.result.conversation.id
}

# ============ 读命令 9-12（会话创建后） ============
Invoke-Read "aios.workspace.conversations.list" @{ projectId = $projectId } $readRoles $null | Out-Null
Invoke-Read "aios.workspace.projects.list" @{} $readRoles $null | Out-Null
Invoke-Read "aios.workspace.conversations.list" @{ projectId = $projectId } $readRoles $null | Out-Null
Invoke-Read "aios.workspace.project.files.list" @{ projectId = $projectId } $readRoles $null | Out-Null

# ============ 删命令 18-19（删两个会话，L2） ============
Invoke-Gated "aios.workspace.conversation.delete" @{ projectId = $projectId; conversationId = $convIds[0] } "L2" "删除会话记录，高影响，需 aios_operator 人审" | Out-Null
Invoke-Gated "aios.workspace.conversation.delete" @{ projectId = $projectId; conversationId = $convIds[1] } "L2" "删除会话记录，高影响，需 aios_operator 人审" | Out-Null

# ============ 删命令 20（删项目，L2，级联清理剩余会话） ============
Invoke-Gated "aios.workspace.project.delete" @{ projectId = $projectId } "L2" "注销项目并级联清理其会话，高影响，需 aios_operator 人审" | Out-Null

# 写原始事件留痕
$events | ConvertTo-Json -Depth 8 | Out-File -LiteralPath (Join-Path $here "live-fire-events.json") -Encoding utf8

$executeCount = ($events | Where-Object { $_.kind -in "execute", "execute-approved" }).Count
$gatedCount = ($events | Where-Object { $_.kind -eq "blocked" }).Count
$allOk = ($events | Where-Object { $_.kind -in "execute", "execute-approved" } | Where-Object { $_.http -ne 200 }).Count -eq 0
Write-Output "业务命令执行条数(含批准后): $executeCount"
Write-Output "受治理写删拦截次数: $gatedCount"
Write-Output "执行类全部 200: $allOk"
Write-Output "事件总数: $($events.Count)"

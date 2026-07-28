const $ = (selector) => document.querySelector(selector)

function formatTime(value) {
  return value ? new Date(value).toLocaleString("zh-CN", { hour12: false }) : "-"
}

function renderCapabilities(items) {
  $("#capability-count").textContent = items.length
  $("#capabilities").innerHTML = items.map((item) => `
    <div class="capability">
      <div>
        <code>${item.command}</code>
        <small>角色：${item.requiredRoles?.join(", ") || "无"}${item.confirmationRequired ? "；需要确认" : ""}</small>
      </div>
      <span class="badge ${item.confirmationRequired ? "confirm" : ""}">
        ${item.confirmationRequired ? "需确认" : "可执行"}
      </span>
    </div>
  `).join("") || `<p class="empty">尚无可用能力</p>`
}

function renderAudit(records) {
  $("#audit-count").textContent = records.length
  $("#audit-caption").textContent = records.length ? `最近 ${records.length} 条` : "暂无记录"
  $("#latest-target").textContent = records[0]?.evidence?.targetReference || "暂无"
  $("#audit-rows").innerHTML = records.map((record) => `
    <tr>
      <td>${formatTime(record.evidence.recordedAt)}</td>
      <td><code>${record.evidence.command}</code></td>
      <td>${record.evidence.policyDecision.allowed ? "已放行" : "已拒绝"}</td>
      <td><code>${record.evidence.targetReference}</code></td>
      <td><code>${record.evidence.executionId}</code></td>
      <td><button class="detail-button" data-execution-id="${record.evidence.executionId}" type="button">查看</button></td>
    </tr>
  `).join("") || `<tr><td class="empty" colspan="5">尚无审计记录</td></tr>`
}

function renderBridges(capabilities) {
  const bridges = capabilities.filter((capability) => capability.command.startsWith("aios.") || capability.command.startsWith("gerp."))
  $("#bridge-caption").textContent = bridges.length ? `已启用 ${bridges.length} 项` : "当前未启用"
  $("#bridge-status").innerHTML = bridges.map((bridge) => `
    <div class="bridge">
      <code>${bridge.command}</code>
      <span>${bridge.requiredRoles?.join(", ") || "无角色限制"}</span>
    </div>
  `).join("") || `<p class="empty">尚未检测到可用 Bridge</p>`
}

async function request(path, options) {
  const response = await fetch(path, options)
  const body = await response.json()
  if (!response.ok) throw new Error(body.message || body.error || "请求失败")
  return body
}

$("#audit-rows").addEventListener("click", async (event) => {
  const executionId = event.target.dataset.executionId
  if (!executionId) return
  try {
    const record = await request(`/v1/audit/${encodeURIComponent(executionId)}`)
    $("#execution-result").textContent = JSON.stringify(record, null, 2)
  } catch (error) {
    $("#execution-result").textContent = error.message
  }
})

async function refresh() {
  try {
    const [health, capabilities, audit, governance] = await Promise.all([
      request("/healthz"),
      request("/v1/capabilities"),
      request("/v1/audit?limit=20"),
      request("/v1/governance/status")
    ])
    $("#health").className = health.status === "ok" ? "health ok" : "health error"
    $("#health").innerHTML = "<span></span> 网关正常"
    renderCapabilities(capabilities.items)
    renderAudit(audit.items)
    renderBridges(governance.capabilities)
    $("#contract-version").textContent = governance.contractVersion || "-"
  } catch (error) {
    $("#health").className = "health error"
    $("#health").innerHTML = "<span></span> 网关不可用"
    $("#execution-result").textContent = error.message
  }
}

$("#refresh").addEventListener("click", refresh)
$("#demo-form").addEventListener("submit", async (event) => {
  event.preventDefault()
  const button = event.currentTarget.querySelector("button")
  button.disabled = true
  try {
    const result = await request("/v1/commands/execute", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        command: "demo.echo",
        idempotencyKey: `console-${crypto.randomUUID()}`,
        actor: { subject: "console.operator", tenantId: "console", roles: ["developer"] },
        payload: { message: $("#message").value },
        traceId: crypto.randomUUID()
      })
    })
    $("#execution-result").textContent = JSON.stringify(result, null, 2)
    await refresh()
  } catch (error) {
    $("#execution-result").textContent = error.message
  } finally {
    button.disabled = false
  }
})

refresh()

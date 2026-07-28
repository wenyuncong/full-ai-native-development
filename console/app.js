const $ = (selector) => document.querySelector(selector)
const tokenStorageKey = "ai-development-kernel.access-token"

$("#access-token").value = sessionStorage.getItem(tokenStorageKey) || ""

function formatTime(value) {
  return value ? new Date(value).toLocaleString("zh-CN", { hour12: false }) : "-"
}

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (character) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#039;"
  }[character]))
}

function statusClass(value) {
  return String(value || "").replace(/[^a-z_]/g, "_")
}

function renderRuntimeCapabilities(items) {
  $("#runtime-caption").textContent = `${items.length} 个可调用入口`
  $("#runtime-capabilities").innerHTML = items.map((item) => `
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

function renderProject(snapshot) {
  const project = snapshot.project
  const git = snapshot.git
  $("#project-name").textContent = project.name
  $("#project-version").textContent = `Project Map ${project.version}`
  $("#project-summary").textContent = project.summary
  $("#goal-count").textContent = project.goals.length
  $("#truth-count").textContent = project.truths.length
  $("#capability-count").textContent = project.capabilities.length
  $("#task-count").textContent = project.tasks.length
  $("#git-status").textContent = git.available ? (git.dirty ? "有变更" : "干净") : "不可用"
  $("#git-summary").innerHTML = git.available
    ? `<span>分支：${escapeHtml(git.branch)}</span><span>提交：${escapeHtml(git.commit)}</span><span class="${git.dirty ? "dirty" : ""}">${git.dirty ? `工作区变更：${git.changes.length}` : "工作区干净"}</span>`
    : `<span class="dirty">${escapeHtml(git.failure || "Git 不可用")}</span>`
  $("#goals").innerHTML = project.goals.map((item) => studioItem(item.title, item.status, item.acceptance, [])).join("")
  $("#truths").innerHTML = project.truths.map((item) => studioItem(item.name, item.kind, [item.location], [item.owner])).join("")
  $("#capabilities").innerHTML = project.capabilities.map((item) => studioItem(item.name, item.status, [item.entry], [item.owner, item.risk])).join("")
  $("#tasks").innerHTML = project.tasks.map((item) => studioItem(item.title, item.status, item.acceptance, [...item.scope, ...item.truthRefs, ...item.capabilityRefs])).join("")
  $("#evidence-caption").textContent = `${project.evidence.length} 条项目证据`
  $("#evidence").innerHTML = project.evidence.map((item) => studioItem(item.summary, item.status, [item.reference], [item.kind])).join("")
}

function studioItem(title, status, details, metadata) {
  return `<article class="studio-item">
    <h3>${escapeHtml(title)}</h3>
    ${details.map((item) => `<p>${escapeHtml(item)}</p>`).join("")}
    <div class="studio-meta">
      <span class="${statusClass(status)}">${escapeHtml(status)}</span>
      ${metadata.map((item) => `<span>${escapeHtml(item)}</span>`).join("")}
    </div>
  </article>`
}

function renderAudit(records) {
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

function renderAuditChain(chain) {
  const status = chain.valid ? "链完整" : "链异常"
  const legacy = chain.legacyRecords || 0
  $("#audit-caption").textContent = chain.valid
    ? `链完整 · ${chain.records || 0} 条${legacy ? ` · 遗留 ${legacy} 条` : ""}`
    : `链异常 · ${chain.failure || "需要检查"}`
}

function renderBridges(bridges) {
  const enabledCount = bridges.filter((bridge) => bridge.enabled).length
  $("#bridge-caption").textContent = `${enabledCount}/${bridges.length} 已启用`
  $("#bridge-status").innerHTML = bridges.map((bridge) => `
    <div class="bridge">
      <div>
        <code>${bridge.id}</code>
        <small>${bridge.capabilities.join(" · ")}</small>
      </div>
      <span class="${bridge.enabled ? "bridge-enabled" : "bridge-disabled"}">${bridge.enabled ? "已启用" : bridge.reason}</span>
    </div>
  `).join("") || `<p class="empty">尚未检测到可用 Bridge</p>`
}

function renderHosts(hosts) {
  const capabilities = hosts.flatMap((host) => host.capabilities || [])
  const activeCount = capabilities.filter((capability) => capability.active).length
  $("#host-caption").textContent = hosts.length
    ? `${hosts.length} 个 Host，${activeCount}/${capabilities.length} 已激活`
    : "未加载"
  $("#host-status").innerHTML = hosts.map((host) => `
    <div class="host">
      <div>
        <code>${host.hostId}</code>
        <small>版本：${host.version}</small>
      </div>
      <div class="host-capabilities">
        ${(host.capabilities || []).map((capability) => `
          <span class="${capability.active ? "host-active" : "host-declared"}">
            ${capability.active ? (capability.policyAligned ? "已激活" : "策略不一致") : "仅声明"} · ${capability.command} · ${capability.riskLevel}
          </span>
        `).join("")}
      </div>
    </div>
  `).join("") || `<p class="empty">启动时可通过 Host Manifest 显式加载</p>`
}

function renderAssetSources(catalog) {
  const sources = catalog.sources || []
  const available = sources.filter((source) => source.available).length
  $("#asset-caption").textContent = `${available}/${sources.length} 可读取`
  $("#asset-sources").innerHTML = sources.map((source) => {
    const fingerprint = source.fingerprint?.available
      ? `${source.fingerprint.branch || "detached"} · ${source.fingerprint.commit}`
      : (source.failure || source.fingerprint?.failure || "来源不可用")
    return `<article class="asset-source">
      <div>
        <h3>${escapeHtml(source.id)}</h3>
        <p>${escapeHtml(source.owner || source.kind)} · ${source.readOnly ? "只读" : "非只读"}</p>
        <small>${escapeHtml(fingerprint)}</small>
      </div>
      <div class="asset-metrics">
        <span>规则 ${source.rules?.length || 0}</span>
        <span>入口 ${source.skillEntrypoints?.length || 0}</span>
        <span>技能 ${source.skills?.length || 0}</span>
      </div>
    </article>`
  }).join("") || `<p class="empty">尚未配置外部来源</p>`
}

async function request(path, options) {
  const token = $("#access-token").value.trim()
  const headers = { ...(options?.headers || {}) }
  if (token) headers.Authorization = `Bearer ${token}`
  const response = await fetch(path, { ...options, headers })
  const body = await response.json()
  if (!response.ok) throw new Error(body.message || body.error || "请求失败")
  return body
}

$("#apply-token").addEventListener("click", () => {
  const token = $("#access-token").value.trim()
  if (token) sessionStorage.setItem(tokenStorageKey, token)
  else sessionStorage.removeItem(tokenStorageKey)
  refresh()
})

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
    const [health, projectMap, capabilities, audit, governance, hosts, auditChain, assets] = await Promise.all([
      request("/healthz"),
      request("/v1/project-map"),
      request("/v1/capabilities"),
      request("/v1/audit?limit=20"),
      request("/v1/governance/status"),
      request("/v1/hosts"),
      request("/v1/audit/chain"),
      request("/v1/assets/sources")
    ])
    $("#health").className = health.status === "ok" ? "health ok" : "health error"
    $("#health").innerHTML = "<span></span> 网关正常"
    renderProject(projectMap)
    renderRuntimeCapabilities(capabilities.items)
    renderAudit(audit.items)
    renderAuditChain(auditChain)
    renderBridges(governance.bridges || [])
    renderHosts(hosts.items || [])
    renderAssetSources(assets)
    if (!projectMap.project) $("#execution-result").textContent = governance.contractVersion || "-"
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

const $ = (selector) => document.querySelector(selector)

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (character) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#039;"
  }[character]))
}

async function request(path, options) {
  const response = await fetch(path, options)
  const body = await response.json()
  if (!response.ok) throw new Error(body.message || body.code || "请求失败")
  return body
}

function renderStatus(status) {
  $("#service").textContent = status.service || "-"
  $("#environment").textContent = status.environment || "-"
  $("#revision").textContent = status.revision || "-"
  $("#status-list").innerHTML = Object.entries(status).map(([key, value]) =>
    `<div><dt>${escapeHtml(key)}</dt><dd>${escapeHtml(value)}</dd></div>`
  ).join("")
}

function renderKernel(summary) {
  $("#audit").textContent = summary.audit?.valid ? `完整 · ${summary.audit.records || 0}` : "需检查"
  $("#source-count").textContent = summary.sources?.filter((source) => source.available).length || 0
  $("#host-count").textContent = `${summary.hosts?.length || 0} 个`
  $("#sources").innerHTML = (summary.sources || []).map((source) => `
    <article>
      <strong>${escapeHtml(source.id)}</strong>
      <span>${escapeHtml(source.owner || "source")} · ${source.available ? "可读取" : "不可用"}</span>
      <small>${escapeHtml(source.commit || "-")} · Skill ${source.skills || 0}</small>
    </article>
  `).join("") || `<p>尚未配置外部来源</p>`
  $("#hosts").innerHTML = (summary.hosts || []).map((host) => `
    <article>
      <strong>${escapeHtml(host.hostId)}</strong>
      <span>${escapeHtml(host.version)}</span>
      <small>${(host.capabilities || []).filter((capability) => capability.active).length}/${(host.capabilities || []).length} 已激活</small>
    </article>
  `).join("") || `<p>尚未加载 Host</p>`
}

function renderTaskSummary(summary) {
  if (summary.empty || !summary.task) {
    $("#task-runtime").textContent = "不可用"
    $("#task-summary").innerHTML = `<p class="empty">未找到匹配任务：${escapeHtml(summary.reason || "任务不存在")}</p>`
    return
  }
  const task = summary.task || {}
  $("#task-runtime").textContent = summary.runtime?.ready ? "可执行" : "待检查"
  $("#task-summary").innerHTML = `
    <article>
      <strong>${escapeHtml(task.title || "-")}</strong>
      <span>${escapeHtml(task.status || "-")} · ${escapeHtml((task.scope || []).join("、") || "-")}</span>
      <small>验收：${escapeHtml((task.acceptance || []).join("；") || "-")}</small>
    </article>
    <article>
      <strong>真相 ${summary.truths?.length || 0} 项 · 能力 ${summary.capabilities?.length || 0} 项</strong>
      <span>来源 ${summary.sources?.available || 0} 可用 / ${summary.sources?.unavailable || 0} 不可用</span>
      <small>${escapeHtml((summary.capabilities || []).map((item) => item.name).join("、") || "无声明能力")}</small>
    </article>
  `
}

async function refresh() {
  try {
    const [status, summary, taskSummary] = await Promise.all([
      request("/api/status"), request("/api/kernel-summary"), request("/api/task-summary")
    ])
    renderStatus(status)
    renderKernel(summary)
    renderTaskSummary(taskSummary)
    $("#health").textContent = "后端与 Kernel 正常"
    $("#health").className = "health ok"
  } catch (error) {
    $("#health").textContent = error.message
    $("#health").className = "health error"
  }
}

$("#verify").addEventListener("click", async () => {
  const button = $("#verify")
  button.disabled = true
  try {
    const result = await request("/api/verify", { method: "POST" })
    $("#evidence").textContent = JSON.stringify(result.evidence, null, 2)
    await refresh()
  } catch (error) {
    $("#evidence").textContent = error.message
  } finally {
    button.disabled = false
  }
})

refresh()

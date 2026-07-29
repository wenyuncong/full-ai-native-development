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

async function refresh() {
  try {
    const [status, summary] = await Promise.all([request("/api/status"), request("/api/kernel-summary")])
    renderStatus(status)
    renderKernel(summary)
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

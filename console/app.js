// ============================================================================
// AI Development Kernel Console - 可扩展骨架
//
// 设计原则：
// - 原生无构建，零依赖，直接通过 Go embed 提供
// - 统一 API client 集中处理 baseURL、认证、错误处理
// - 模块化区块结构，每个区块独立渲染，便于未来扩展
// - 占位区块仅为结构预留，不实现具体功能
// ============================================================================

const $ = (selector) => document.querySelector(selector)
const tokenStorageKey = "ai-development-kernel.access-token"
const authTokenKey = "ai-development-kernel.auth-token"
const authUserKey = "ai-development-kernel.auth-user"

// Auth state
const auth = {
  mode: "local", // "local" or "saas"
  get token() { return localStorage.getItem(authTokenKey) || "" },
  set token(v) { v ? localStorage.setItem(authTokenKey, v) : localStorage.removeItem(authTokenKey) },
  get user() {
    try { return JSON.parse(localStorage.getItem(authUserKey) || "null") } catch { return null }
  },
  set user(v) { v ? localStorage.setItem(authUserKey, JSON.stringify(v)) : localStorage.removeItem(authUserKey) },
  get tenant() {
    try { return JSON.parse(localStorage.getItem("ai-development-kernel.tenant") || "null") } catch { return null }
  },
  set tenant(v) { v ? localStorage.setItem("ai-development-kernel.tenant", JSON.stringify(v)) : localStorage.removeItem("ai-development-kernel.tenant") },
  get isLoggedIn() { return !!this.token },
  get isAdmin() { return this.user?.role === "admin" },
  get isSaaS() { return this.mode === "saas" },
  clear() { this.token = ""; this.user = null; this.tenant = null }
}

$("#access-token").value = sessionStorage.getItem(tokenStorageKey) || ""

// ============================================================================
// 统一 API Client
// ============================================================================

const api = {
  baseURL: "",

  async request(path, options = {}) {
    const token = auth.token || $("#access-token").value.trim()
    const headers = { ...(options.headers || {}) }
    if (token) headers.Authorization = `Bearer ${token}`

    const url = this.baseURL + path
    const response = await fetch(url, { ...options, headers })

    let body
    try {
      body = await response.json()
    } catch {
      body = null
    }

    if (!response.ok) {
      const message = body?.message || body?.error || `请求失败 (${response.status})`
      throw new Error(message)
    }

    return body
  },

  // 健康检查
  health() {
    return this.request("/healthz")
  },

  // 项目地图
  projectMap() {
    return this.request("/v1/project-map")
  },

  // 运行时能力
  capabilities() {
    return this.request("/v1/capabilities")
  },

  // 审计列表
  auditList(limit = 20) {
    return this.request(`/v1/audit?limit=${limit}`)
  },

  // 审计详情
  auditDetail(executionId) {
    return this.request(`/v1/audit/${encodeURIComponent(executionId)}`)
  },

  // 审计链状态
  auditChain() {
    return this.request("/v1/audit/chain")
  },

  // 治理状态
  governanceStatus() {
    return this.request("/v1/governance/status")
  },

  // Host 列表
  hosts() {
    return this.request("/v1/hosts")
  },

  // 资产来源
  assetSources() {
    return this.request("/v1/assets/sources")
  },

  // 执行命令（仅用于 demo.echo）
  executeCommand(command, payload, idempotencyKey) {
    return this.request("/v1/commands/execute", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        command,
        idempotencyKey,
        actor: { subject: "console.operator", tenantId: "console", roles: ["developer"] },
        payload,
        traceId: crypto.randomUUID()
      })
    })
  },

  // Mission 列表
  missions() {
    return this.request("/v1/missions")
  },

  // 创建 Mission
  createMission(data) {
    return this.request("/v1/missions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data)
    })
  },

  // Mission 详情
  missionDetail(missionId) {
    return this.request(`/v1/missions/${encodeURIComponent(missionId)}`)
  },

  // Mission 事件
  missionEvents(missionId) {
    return this.request(`/v1/missions/${encodeURIComponent(missionId)}/events`)
  },

  // Mission 的 TaskGraph 列表
  missionTaskGraphs(missionId) {
    return this.request(`/v1/missions/${encodeURIComponent(missionId)}/taskgraphs`)
  },

  // Mission 的 TaskRun 列表
  missionTaskRuns(missionId) {
    return this.request(`/v1/missions/${encodeURIComponent(missionId)}/task-runs`)
  },

  // Mission 的审查记录
  missionReviewRecords(missionId) {
    return this.request(`/v1/missions/${encodeURIComponent(missionId)}/review-records`)
  },

  // SaaS 状态
  saasStatus() {
    return this.request("/v1/saas/status")
  },

  // Auth: register
  register(username, password, role) {
    return this.request("/v1/auth/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ username, password, role })
    })
  },

  // Auth: login
  login(username, password) {
    return this.request("/v1/auth/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ username, password })
    })
  },

  // Auth: logout
  logout() {
    return this.request("/v1/auth/logout", { method: "POST" })
  },

  // Auth: change password
  changePassword(oldPassword, newPassword) {
    return this.request("/v1/auth/change-password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ oldPassword, newPassword })
    })
  },

  // Users: list
  users() {
    return this.request("/v1/users")
  },

  // Users: create
  createUser(username, password, role) {
    return this.request("/v1/users", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ username, password, role })
    })
  },

  // Users: set role
  setUserRole(userId, role) {
    return this.request(`/v1/users/${encodeURIComponent(userId)}/role`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ role })
    })
  },

  // Users: set active
  setUserActive(userId, active) {
    return this.request(`/v1/users/${encodeURIComponent(userId)}/active`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ active })
    })
  },

  // Users: reset password
  resetUserPassword(userId, newPassword) {
    return this.request(`/v1/users/${encodeURIComponent(userId)}/reset-password`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ newPassword })
    })
  },

  // Users: delete
  deleteUser(userId) {
    return this.request(`/v1/users/${encodeURIComponent(userId)}`, { method: "DELETE" })
  },

  // SaaS: register tenant + first user
  saasRegister(tenantName, username, password) {
    return this.request("/v1/saas/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ tenantName, username, password })
    })
  },

  // SaaS: login
  saasLogin(tenantName, username, password) {
    return this.request("/v1/saas/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ tenantName, username, password })
    })
  },

  // SaaS: logout
  saasLogout() {
    return this.request("/v1/saas/logout", { method: "POST" })
  },

  // SaaS: change password
  saasChangePassword(oldPassword, newPassword) {
    return this.request("/v1/saas/change-password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ oldPassword, newPassword })
    })
  },

  // SaaS: tenant info
  saasTenant() { return this.request("/v1/saas/tenant") },

  // SaaS: users list
  saasUsers() { return this.request("/v1/saas/users") },

  // SaaS: create user
  saasCreateUser(username, password, role) {
    return this.request("/v1/saas/users", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ username, password, role })
    })
  },

  // SaaS: set user role
  saasSetUserRole(userId, role) {
    return this.request(`/v1/saas/users/${encodeURIComponent(userId)}/role`, {
      method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ role })
    })
  },

  // SaaS: set user active
  saasSetUserActive(userId, active) {
    return this.request(`/v1/saas/users/${encodeURIComponent(userId)}/active`, {
      method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ active })
    })
  },

  // SaaS: reset user password
  saasResetUserPassword(userId, newPassword) {
    return this.request(`/v1/saas/users/${encodeURIComponent(userId)}/reset-password`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ newPassword })
    })
  },

  // SaaS: delete user
  saasDeleteUser(userId) {
    return this.request(`/v1/saas/users/${encodeURIComponent(userId)}`, { method: "DELETE" })
  },

  // SaaS: subscription
  saasSubscription() { return this.request("/v1/saas/subscription") },

  // SaaS: upgrade plan
  saasUpgrade(plan, provider) {
    return this.request("/v1/saas/subscription/upgrade", {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ plan, provider })
    })
  },

  // SaaS: quotas
  saasQuotas() { return this.request("/v1/saas/quotas") },

  // SaaS: usage
  saasUsage() { return this.request("/v1/saas/usage") },

  // SaaS: payments
  saasPayments() { return this.request("/v1/saas/payments") },

  // SaaS: confirm payment (mock)
  saasConfirmPayment(paymentId) {
    return this.request(`/v1/saas/payments/${encodeURIComponent(paymentId)}/confirm`, { method: "POST" })
  },

  // SaaS: plans (public, no auth needed)
  saasPlans() { return this.request("/v1/saas/plans") }
}

// ============================================================================
// 工具函数
// ============================================================================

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

// ============================================================================
// 区块模块：每个区块负责自己的渲染
// ============================================================================

const sections = {
  // 健康状态
  health: {
    render(data) {
      const el = $("#health")
      if (data.status === "ok") {
        el.className = "health ok"
        el.innerHTML = "<span></span> 网关正常"
      } else {
        el.className = "health error"
        el.innerHTML = "<span></span> 网关异常"
      }
    },
    renderError(message) {
      const el = $("#health")
      el.className = "health error"
      el.innerHTML = `<span></span> ${escapeHtml(message)}`
    }
  },

  // 项目概览
  project: {
    render(snapshot) {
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
  },

  // 运行时能力
  runtimeCapabilities: {
    render(items) {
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
  },

  // 审计列表
  audit: {
    render(records) {
      $("#audit-rows").innerHTML = records.map((record) => `
        <tr>
          <td>${formatTime(record.evidence.recordedAt)}</td>
          <td><code>${record.evidence.command}</code></td>
          <td>${record.evidence.policyDecision.allowed ? "已放行" : "已拒绝"}</td>
          <td><code>${record.evidence.targetReference}</code></td>
          <td><code>${record.evidence.executionId}</code></td>
          <td><button class="detail-button" data-execution-id="${record.evidence.executionId}" type="button">查看</button></td>
        </tr>
      `).join("") || `<tr><td class="empty" colspan="6">尚无审计记录</td></tr>`
    },

    renderChain(chain) {
      const legacy = chain.legacyRecords || 0
      $("#audit-caption").textContent = chain.valid
        ? `链完整 · ${chain.records || 0} 条${legacy ? ` · 遗留 ${legacy} 条` : ""}`
        : `链异常 · ${chain.failure || "需要检查"}`
    }
  },

  // 领域 Bridge
  bridges: {
    render(bridges) {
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
  },

  // 接入 Host
  hosts: {
    render(hosts) {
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
  },

  // 外部规则与技能来源
  assets: {
    render(catalog) {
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
  },

  // 执行结果
  execution: {
    renderResult(data) {
      $("#execution-result").textContent = JSON.stringify(data, null, 2)
    },
    renderError(message) {
      $("#execution-result").textContent = message
    }
  },

  // ==========================================================================
  // 任务管理（Mission）
  // ==========================================================================

  missions: {
    currentMissionId: null,

    async render() {
      await this.loadList()
    },

    async loadList() {
      try {
        const data = await api.missions()
        const items = data.items || []
        $("#missions-list").innerHTML = items.map((m) => `
          <article class="studio-item mission-item" data-mission-id="${escapeHtml(m.missionId)}">
            <h3>${escapeHtml(m.title || m.missionId)}</h3>
            <p>项目：${escapeHtml(m.projectId || "-")}</p>
            <p>目标：${escapeHtml(m.goal || "-")}</p>
            <div class="studio-meta">
              <span class="${statusClass(m.status)}">${escapeHtml(m.status || "unknown")}</span>
              <span>${escapeHtml(m.missionId)}</span>
            </div>
          </article>
        `).join("") || `<p class="empty">尚无 Mission，点击上方创建</p>`

        // 绑定点击事件
        document.querySelectorAll(".mission-item").forEach((el) => {
          el.addEventListener("click", () => this.loadDetail(el.dataset.missionId))
        })

        // 更新调度和审批的 Mission 下拉框
        this.updateMissionSelects(items)
      } catch (error) {
        $("#missions-list").innerHTML = `<p class="empty">加载失败：${escapeHtml(error.message)}</p>`
      }
    },

    updateMissionSelects(items) {
      const options = items.map((m) => `<option value="${escapeHtml(m.missionId)}">${escapeHtml(m.title || m.missionId)}</option>`).join("")
      const defaultOption = `<option value="">-- 选择 Mission --</option>`
      const schedulerSelect = $("#scheduler-mission-select")
      const approvalSelect = $("#approval-mission-select")
      if (schedulerSelect) schedulerSelect.innerHTML = defaultOption + options
      if (approvalSelect) approvalSelect.innerHTML = defaultOption + options
    },

    async loadDetail(missionId) {
      this.currentMissionId = missionId
      try {
        const [detail, events] = await Promise.all([
          api.missionDetail(missionId),
          api.missionEvents(missionId)
        ])
        $("#mission-detail-panel").style.display = "block"
        $("#mission-detail-id").textContent = missionId
        $("#mission-detail").textContent = JSON.stringify(detail, null, 2)

        const eventItems = events.items || events || []
        $("#mission-events").innerHTML = Array.isArray(eventItems) ? eventItems.map((e) => `
          <article class="studio-item">
            <h3>${escapeHtml(e.type || e.eventType || "event")}</h3>
            <p>${escapeHtml(e.message || e.summary || "")}</p>
            <div class="studio-meta"><span>${formatTime(e.occurredAt || e.timestamp)}</span></div>
          </article>
        `).join("") : `<p class="empty">无事件</p>`
      } catch (error) {
        $("#mission-detail").textContent = `加载失败：${error.message}`
      }
    },

    async create(formData) {
      try {
        const acceptance = formData.acceptance
          ? formData.acceptance.split(",").map((s) => s.trim()).filter(Boolean)
          : []
        const result = await api.createMission({
          missionId: formData.missionId,
          projectId: formData.projectId,
          title: formData.title,
          goal: formData.goal,
          acceptance,
          skillIds: []
        })
        await this.loadList()
        return result
      } catch (error) {
        throw error
      }
    }
  },

  // 调度管理（Scheduler）
  scheduler: {
    async render() {
      await this.loadSummary()
    },

    async loadSummary() {
      try {
        const missions = await api.missions()
        const missionItems = missions.items || []
        let totalSG = 0, totalTR = 0, pending = 0, running = 0, done = 0

        for (const m of missionItems) {
          try {
            const [sgData, trData] = await Promise.all([
              api.missionTaskGraphs(m.missionId),
              api.missionTaskRuns(m.missionId)
            ])
            totalSG += (sgData.items || sgData || []).length
            const runs = trData.items || trData || []
            totalTR += runs.length
            runs.forEach((r) => {
              const s = (r.status || "").toLowerCase()
              if (s.includes("pending") || s.includes("scheduled")) pending++
              else if (s.includes("running") || s.includes("started")) running++
              else if (s.includes("done") || s.includes("completed") || s.includes("finished")) done++
            })
          } catch { /* skip mission on error */ }
        }

        $("#sg-count").textContent = totalSG
        $("#tr-count").textContent = totalTR
        $("#pending-count").textContent = pending
        $("#running-count").textContent = running
        $("#done-count").textContent = done
      } catch (error) {
        $("#scheduler-summary").innerHTML = `<p class="empty">加载失败：${escapeHtml(error.message)}</p>`
      }
    },

    async loadTaskGraphs(missionId) {
      if (!missionId) {
        $("#taskgraphs-list").innerHTML = `<p class="empty">请先选择 Mission</p>`
        return
      }
      try {
        const data = await api.missionTaskGraphs(missionId)
        const items = data.items || data || []
        $("#taskgraphs-list").innerHTML = items.map((g) => `
          <article class="studio-item">
            <h3>${escapeHtml(g.taskGraphId || g.id || "unknown")}</h3>
            <p>任务数：${g.tasks ? g.tasks.length : (g.taskCount || "-")}</p>
            <div class="studio-meta">
              <span class="${statusClass(g.status)}">${escapeHtml(g.status || "unknown")}</span>
            </div>
          </article>
        `).join("") || `<p class="empty">该 Mission 尚无 TaskGraph</p>`
      } catch (error) {
        $("#taskgraphs-list").innerHTML = `<p class="empty">加载失败：${escapeHtml(error.message)}</p>`
      }
    },

    async loadTaskRuns(missionId) {
      if (!missionId) {
        $("#taskruns-rows").innerHTML = `<tr><td class="empty" colspan="6">请先选择 Mission</td></tr>`
        $("#scheduler-caption").textContent = "未选择"
        return
      }
      try {
        const data = await api.missionTaskRuns(missionId)
        const items = data.items || data || []
        $("#scheduler-caption").textContent = `${items.length} 条记录`
        $("#taskruns-rows").innerHTML = items.map((r) => `
          <tr>
            <td><code>${escapeHtml(r.taskRunId || r.id || "-")}</code></td>
            <td>${escapeHtml(r.taskId || r.taskRef || "-")}</td>
            <td><span class="${statusClass(r.status)}">${escapeHtml(r.status || "-")}</span></td>
            <td>${escapeHtml(r.executor || r.assignee || "-")}</td>
            <td>${formatTime(r.createdAt || r.startedAt)}</td>
            <td><button class="detail-button" data-taskrun-id="${escapeHtml(r.taskRunId || r.id || "")}" type="button">详情</button></td>
          </tr>
        `).join("") || `<tr><td class="empty" colspan="6">尚无 TaskRun</td></tr>`
      } catch (error) {
        $("#taskruns-rows").innerHTML = `<tr><td class="empty" colspan="6">加载失败：${escapeHtml(error.message)}</td></tr>`
      }
    }
  },

  // 审批管理（Approvals / Review）
  approvals: {
    targetRecordId: null,

    async render() {
      // 等待 Mission 列表加载后由事件触发
    },

    async loadRecords(missionId) {
      if (!missionId) {
        $("#approvals-rows").innerHTML = `<tr><td class="empty" colspan="7">请先选择 Mission</td></tr>`
        this.updateSummary([])
        return
      }
      try {
        const data = await api.missionReviewRecords(missionId)
        const items = data.items || data || []
        this.updateSummary(items)
        $("#approvals-rows").innerHTML = items.map((r) => {
          const status = r.status || r.decision || "pending"
          const statusLower = String(status).toLowerCase()
          let actionBtn = ""
          if (statusLower.includes("pending") || statusLower.includes("awaiting")) {
            actionBtn = `<button class="detail-button" data-record-id="${escapeHtml(r.recordId || r.id || r.taskRunId || "")}" type="button">审批</button>`
          }
          return `
          <tr>
            <td><code>${escapeHtml(r.recordId || r.id || "-")}</code></td>
            <td>${escapeHtml(r.kind || r.type || "review")}</td>
            <td><span class="${statusClass(status)}">${escapeHtml(status)}</span></td>
            <td>${escapeHtml(r.decidedBy || r.reviewer || "-")}</td>
            <td>${escapeHtml(r.comment || r.reason || "")}</td>
            <td>${formatTime(r.decidedAt || r.createdAt)}</td>
            <td>${actionBtn}</td>
          </tr>`
        }).join("") || `<tr><td class="empty" colspan="7">尚无审查记录</td></tr>`
      } catch (error) {
        $("#approvals-rows").innerHTML = `<tr><td class="empty" colspan="7">加载失败：${escapeHtml(error.message)}</td></tr>`
      }
    },

    updateSummary(items) {
      let pending = 0, approved = 0, rejected = 0
      items.forEach((r) => {
        const s = String(r.status || r.decision || "").toLowerCase()
        if (s.includes("pending") || s.includes("awaiting")) pending++
        else if (s.includes("approve") || s.includes("pass") || s.includes("allowed")) approved++
        else if (s.includes("reject") || s.includes("deny") || s.includes("blocked")) rejected++
      })
      $("#approval-pending").textContent = pending
      $("#approval-approved").textContent = approved
      $("#approval-rejected").textContent = rejected
      $("#approval-total").textContent = items.length
    },

    showActionPanel(recordId) {
      this.targetRecordId = recordId
      $("#approval-action-panel").style.display = "block"
      $("#approval-target-id").textContent = recordId
      $("#approval-result").textContent = "等待提交"
    },

    async submitDecision(decision, comment) {
      if (!this.targetRecordId) throw new Error("未选择审批目标")
      // 通过命令执行接口提交审批决策
      const result = await api.executeCommand(
        "review.decision.submit",
        { recordId: this.targetRecordId, decision, comment },
        `approval-${crypto.randomUUID()}`
      )
      $("#approval-result").textContent = JSON.stringify(result, null, 2)
      return result
    }
  },

  // 租户 / SaaS 管理
  tenants: {
    async render() {
      await this.loadAll()
    },

    async loadAll() {
      try {
        const status = await api.saasStatus()
        this.renderStatus(status)

        if (!status.enabled) {
          $("#saas-tenant").innerHTML = `<p class="empty">SaaS 未启用（设置 AI_KERNEL_STANDALONE_SAAS_ROOT 启用）</p>`
          $("#saas-subscription").innerHTML = `<p class="empty">未启用</p>`
          $("#saas-quota").innerHTML = `<p class="empty">未启用</p>`
          $("#saas-usage").innerHTML = `<p class="empty">未启用</p>`
          $("#saas-workspace").textContent = "SaaS 未启用"
          return
        }

        // 并行加载所有 SaaS 数据
        const [tenant, subscription, quota, usage, workspace] = await Promise.allSettled([
          api.executeCommand("saas.tenant.info.read", {}, `saas-tenant-${crypto.randomUUID()}`),
          api.executeCommand("saas.subscription.read", {}, `saas-sub-${crypto.randomUUID()}`),
          api.executeCommand("saas.quota.read", {}, `saas-quota-${crypto.randomUUID()}`),
          api.executeCommand("saas.usage.read", {}, `saas-usage-${crypto.randomUUID()}`),
          api.executeCommand("example.workspace.status.read", {}, `saas-ws-${crypto.randomUUID()}`)
        ])

        this.renderKeyValue("saas-tenant", tenant, "tenant")
        this.renderKeyValue("saas-subscription", subscription, "subscription")
        this.renderKeyValue("saas-quota", quota, "quota")
        this.renderKeyValue("saas-usage", usage, "usage")

        if (workspace.status === "fulfilled") {
          $("#saas-workspace").textContent = JSON.stringify(workspace.value, null, 2)
        } else {
          $("#saas-workspace").textContent = `加载失败：${workspace.reason?.message || "unknown"}`
        }
      } catch (error) {
        $("#saas-status").innerHTML = `<p class="empty">加载失败：${escapeHtml(error.message)}</p>`
      }
    },

    renderStatus(status) {
      $("#saas-status").innerHTML = `
        <article class="studio-item">
          <h3>SaaS Bridge</h3>
          <p>状态：${status.enabled ? "已启用" : "未启用"}</p>
          <p>根目录：${escapeHtml(status.root || "-")}</p>
          <p>模式：${escapeHtml(status.mode || "-")}</p>
          <div class="studio-meta">
            ${(status.commands || []).map((c) => `<span><code>${escapeHtml(c)}</code></span>`).join("")}
          </div>
        </article>
      `
    },

    renderKeyValue(elementId, promiseResult, dataKey) {
      const el = document.getElementById(elementId)
      if (!el) return
      if (promiseResult.status === "rejected") {
        el.innerHTML = `<p class="empty">加载失败：${escapeHtml(promiseResult.reason?.message || "unknown")}</p>`
        return
      }
      const data = promiseResult.value?.output?.[dataKey] || promiseResult.value?.output || {}
      const entries = Object.entries(data)
      el.innerHTML = entries.map(([k, v]) => `
        <article class="studio-item">
          <h3>${escapeHtml(k)}</h3>
          <p>${escapeHtml(typeof v === "object" ? JSON.stringify(v) : String(v))}</p>
        </article>
      `).join("") || `<p class="empty">无数据</p>`
    }
  },

  // 用户管理
  users: {
    async render() {
      await this.loadList()
    },

    async loadList() {
      try {
        const data = auth.isSaaS ? await api.saasUsers() : await api.users()
        const items = data.items || []
        $("#users-rows").innerHTML = items.map((u) => `
          <tr>
            <td><strong>${escapeHtml(u.username)}</strong></td>
            <td><span class="${statusClass(u.role)}">${escapeHtml(u.role)}</span></td>
            <td>${u.active ? '<span style="color:#176746;">启用</span>' : '<span style="color:#a3322a;">禁用</span>'}</td>
            <td>${formatTime(u.createdAt)}</td>
            <td>${formatTime(u.lastLoginAt)}</td>
            <td>
              <button class="detail-button" data-action="role" data-id="${escapeHtml(u.id)}" data-username="${escapeHtml(u.username)}">角色</button>
              <button class="detail-button" data-action="toggle" data-id="${escapeHtml(u.id)}" data-active="${u.active}">${u.active ? "禁用" : "启用"}</button>
              <button class="detail-button" data-action="reset" data-id="${escapeHtml(u.id)}" data-username="${escapeHtml(u.username)}">重置密码</button>
              <button class="detail-button" data-action="delete" data-id="${escapeHtml(u.id)}" data-username="${escapeHtml(u.username)}" style="color:#a3322a;">删除</button>
            </td>
          </tr>
        `).join("") || `<tr><td class="empty" colspan="6">尚无用户</td></tr>`
      } catch (error) {
        $("#users-rows").innerHTML = `<tr><td class="empty" colspan="6">加载失败：${escapeHtml(error.message)}</td></tr>`
      }
    }
  },

  // 订阅与计费（SaaS模式）
  billing: {
    async render() {
      // billing 未启用时显示「未启用/不可用」空态，口径与租户面板一致
      if (!auth.isSaaS) {
        $("#billing-plan").textContent = "未启用"
        $("#subscription-info").innerHTML = `<p class="empty">订阅与计费未启用（SaaS 模式不可用）</p>`
        $("#plans-grid").innerHTML = `<p class="empty">未启用</p>`
        $("#usage-rows").innerHTML = `<tr><td class="empty" colspan="5">未启用</td></tr>`
        $("#payments-rows").innerHTML = `<tr><td class="empty" colspan="6">未启用</td></tr>`
        return
      }
      await Promise.all([this.loadSubscription(), this.loadPlans(), this.loadUsage(), this.loadPayments()])
    },
    async loadSubscription() {
      try {
        const sub = await api.saasSubscription()
        $("#billing-plan").textContent = sub.plan
        const names = { free: "免费版", pro: "专业版", enterprise: "企业版" }
        $("#subscription-info").innerHTML = `
          <article class="studio-item"><h3>套餐</h3><p>${names[sub.plan] || sub.plan}</p></article>
          <article class="studio-item"><h3>状态</h3><p><span class="${statusClass(sub.status)}">${sub.status}</span></p></article>
          <article class="studio-item"><h3>当前周期</h3><p>${sub.currentPeriodStart ? formatTime(sub.currentPeriodStart) + " ~ " + formatTime(sub.currentPeriodEnd) : "永久（免费版）"}</p></article>
        `
      } catch (e) { $("#subscription-info").innerHTML = `<p class="empty">加载失败</p>` }
    },
    async loadPlans() {
      try {
        const data = await api.saasPlans()
        const names = { free: "免费版", pro: "专业版", enterprise: "企业版" }
        $("#plans-grid").innerHTML = (data.items || []).map((p) => `
          <article class="studio-item">
            <h3>${names[p.id] || p.name}</h3>
            <p style="font-size:18px;font-weight:700;">${p.price === 0 ? "免费" : "¥" + (p.price / 100) + "/月"}</p>
            <p style="font-size:11px;color:#64748b;">用户:${p.limits.users === 0 ? "无限" : p.limits.users} 任务:${p.limits.missions === 0 ? "无限" : p.limits.missions} API:${p.limits.api_calls === 0 ? "无限" : p.limits.api_calls}/月</p>
            ${p.id !== "free" ? `<button class="primary-button" data-upgrade="${p.id}" style="margin-top:6px;font-size:12px;padding:6px 12px;">升级</button>` : ""}
          </article>
        `).join("")
      } catch (e) { $("#plans-grid").innerHTML = `<p class="empty">加载失败</p>` }
    },
    async loadUsage() {
      try {
        const data = await api.saasUsage()
        $("#usage-rows").innerHTML = (data.items || []).map((u) => {
          const pct = u.unlimited || u.limit === 0 ? 0 : Math.round((u.current / u.limit) * 100)
          return `<tr><td><strong>${escapeHtml(u.resource)}</strong></td><td>${u.current}</td><td>${u.unlimited || u.limit === 0 ? "无限" : u.limit}</td><td>${escapeHtml(u.period)}</td><td><span class="${pct >= 90 ? "status-rejected" : "status-approved"}">${u.unlimited ? "无限" : pct >= 90 ? "即将超限" : "正常"}</span></td></tr>`
        }).join("") || `<tr><td class="empty" colspan="5">无数据</td></tr>`
      } catch (e) { $("#usage-rows").innerHTML = `<tr><td class="empty" colspan="5">加载失败</td></tr>` }
    },
    async loadPayments() {
      try {
        const data = await api.saasPayments()
        $("#payments-rows").innerHTML = (data.items || []).map((p) => `
          <tr><td style="font-size:11px;">${escapeHtml(p.id.substring(0, 8))}…</td><td>¥${(p.amount / 100).toFixed(2)}</td><td><span class="${statusClass(p.status)}">${escapeHtml(p.status)}</span></td><td>${escapeHtml(p.provider)}</td><td>${formatTime(p.createdAt)}</td><td>${p.status === "pending" ? `<button class="detail-button" data-confirm-payment="${escapeHtml(p.id)}">确认(Mock)</button>` : ""}</td></tr>
        `).join("") || `<tr><td class="empty" colspan="6">无支付记录</td></tr>`
      } catch (e) { $("#payments-rows").innerHTML = `<tr><td class="empty" colspan="6">加载失败</td></tr>` }
    }
  }
}
// ============================================================================
// 导航与路由（极简 hash 路由）
// ============================================================================

const nav = {
  sections: [
    { id: "overview", label: "概览", default: true },
    { id: "missions", label: "任务" },
    { id: "scheduler", label: "调度" },
    { id: "approvals", label: "审批" },
    { id: "audit", label: "审计" },
    { id: "hosts", label: "Host" },
    { id: "assets", label: "来源" },
    { id: "tenants", label: "租户" },
    { id: "users", label: "用户管理", adminOnly: true },
    { id: "billing", label: "订阅与计费", saasOnly: true }
  ],

  init() {
    window.addEventListener("hashchange", () => this.handleRoute())
    this.handleRoute()
  },

  handleRoute() {
    const hash = window.location.hash.slice(1) || "overview"
    this.showSection(hash)
    this.updateActiveNav(hash)
  },

  showSection(sectionId) {
    document.querySelectorAll("[data-section]").forEach((el) => {
      el.style.display = el.dataset.section === sectionId ? "block" : "none"
    })

    // 区块加载
    if (sectionId === "missions") sections.missions.render()
    if (sectionId === "scheduler") sections.scheduler.render()
    if (sectionId === "approvals") sections.approvals.render()
    if (sectionId === "tenants") sections.tenants.render()
    if (sectionId === "users") sections.users.render()
    if (sectionId === "billing") sections.billing.render()
  },

  updateActiveNav(sectionId) {
    document.querySelectorAll("[data-nav]").forEach((el) => {
      el.classList.toggle("active", el.dataset.nav === sectionId)
    })
  }
}

// ============================================================================
// 事件绑定
// ============================================================================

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
    const record = await api.auditDetail(executionId)
    sections.execution.renderResult(record)
  } catch (error) {
    sections.execution.renderError(error.message)
  }
})

$("#refresh").addEventListener("click", refresh)

$("#demo-form").addEventListener("submit", async (event) => {
  event.preventDefault()
  const button = event.currentTarget.querySelector("button")
  button.disabled = true
  try {
    const result = await api.executeCommand(
      "demo.echo",
      { message: $("#message").value },
      `console-${crypto.randomUUID()}`
    )
    sections.execution.renderResult(result)
    await refresh()
  } catch (error) {
    sections.execution.renderError(error.message)
  } finally {
    button.disabled = false
  }
})

// ============================================================================
// Mission 事件
// ============================================================================

$("#mission-form").addEventListener("submit", async (event) => {
  event.preventDefault()
  const button = event.currentTarget.querySelector("button")
  button.disabled = true
  try {
    const formData = Object.fromEntries(new FormData(event.currentTarget))
    await sections.missions.create(formData)
    event.currentTarget.reset()
    sections.execution.renderResult({ ok: true, message: "Mission 创建成功" })
  } catch (error) {
    sections.execution.renderError(error.message)
  } finally {
    button.disabled = false
  }
})

$("#refresh-missions").addEventListener("click", () => sections.missions.loadList())
$("#refresh-mission-events").addEventListener("click", () => {
  if (sections.missions.currentMissionId) sections.missions.loadDetail(sections.missions.currentMissionId)
})

// ============================================================================
// Scheduler 事件
// ============================================================================

$("#refresh-scheduler").addEventListener("click", () => sections.scheduler.loadSummary())
$("#scheduler-mission-select").addEventListener("change", (event) => {
  const missionId = event.target.value
  sections.scheduler.loadTaskGraphs(missionId)
  sections.scheduler.loadTaskRuns(missionId)
})

$("#taskruns-rows").addEventListener("click", async (event) => {
  const taskRunId = event.target.dataset.taskrunId
  if (!taskRunId) return
  try {
    const detail = await api.request(`/v1/task-runs/${encodeURIComponent(taskRunId)}`)
    sections.execution.renderResult(detail)
  } catch (error) {
    sections.execution.renderError(error.message)
  }
})

// ============================================================================
// Approvals 事件
// ============================================================================

$("#refresh-approvals").addEventListener("click", () => {
  const missionId = $("#approval-mission-select").value
  sections.approvals.loadRecords(missionId)
})

$("#approval-mission-select").addEventListener("change", (event) => {
  sections.approvals.loadRecords(event.target.value)
})

$("#approvals-rows").addEventListener("click", (event) => {
  const recordId = event.target.dataset.recordId
  if (recordId) sections.approvals.showActionPanel(recordId)
})

$("#approval-form").addEventListener("submit", async (event) => {
  event.preventDefault()
  const button = event.currentTarget.querySelector("button")
  button.disabled = true
  try {
    await sections.approvals.submitDecision(
      $("#approval-decision").value,
      $("#approval-comment").value
    )
    const missionId = $("#approval-mission-select").value
    if (missionId) await sections.approvals.loadRecords(missionId)
  } catch (error) {
    $("#approval-result").textContent = `提交失败：${error.message}`
  } finally {
    button.disabled = false
  }
})

// ============================================================================
// SaaS / Tenant 事件
// ============================================================================

$("#refresh-saas").addEventListener("click", () => sections.tenants.loadAll())

// ============================================================================
// 主刷新函数
// ============================================================================

async function refresh() {
  // 逐端点独立加载：单个端点失败只降级对应面板并显示局部错误，
  // 不再全局渲染「网关不可用」、不中断其余面板。
  const guard = async (fn) => {
    try { return { ok: true, value: await fn() } }
    catch (error) { return { ok: false, error } }
  }

  const [health, projectMap, capabilities, audit, governance, hosts, auditChain, assets] = await Promise.all([
    guard(() => api.health()),
    guard(() => api.projectMap()),
    guard(() => api.capabilities()),
    guard(() => api.auditList(20)),
    guard(() => api.governanceStatus()),
    guard(() => api.hosts()),
    guard(() => api.auditChain()),
    guard(() => api.assetSources())
  ])

  if (health.ok) sections.health.render(health.value)
  else sections.health.renderError("健康检查失败：" + health.error.message)

  if (projectMap.ok) {
    sections.project.render(projectMap.value)
  } else {
    $("#project-name").textContent = "项目地图加载失败"
    $("#project-version").textContent = "不可用"
    $("#project-summary").textContent = projectMap.error.message
    $("#goals").innerHTML = `<p class="empty">加载失败：${escapeHtml(projectMap.error.message)}</p>`
    $("#truths").innerHTML = ""
    $("#capabilities").innerHTML = ""
    $("#tasks").innerHTML = ""
    $("#evidence").innerHTML = ""
  }

  if (capabilities.ok) sections.runtimeCapabilities.render(capabilities.value.items)
  else $("#runtime-capabilities").innerHTML = `<p class="empty">加载失败：${escapeHtml(capabilities.error.message)}</p>`

  if (audit.ok) sections.audit.render(audit.value.items)
  else $("#audit-rows").innerHTML = `<tr><td class="empty" colspan="6">加载失败：${escapeHtml(audit.error.message)}</td></tr>`

  if (governance.ok) sections.bridges.render(governance.value.bridges || [])
  else $("#bridge-status").innerHTML = `<p class="empty">加载失败：${escapeHtml(governance.error.message)}</p>`

  if (hosts.ok) sections.hosts.render(hosts.value.items || [])
  else $("#host-status").innerHTML = `<p class="empty">加载失败：${escapeHtml(hosts.error.message)}</p>`

  if (auditChain.ok) sections.audit.renderChain(auditChain.value)
  else $("#audit-caption").textContent = "审计链加载失败：" + auditChain.error.message

  if (assets.ok) sections.assets.render(assets.value)
  else $("#asset-sources").innerHTML = `<p class="empty">加载失败：${escapeHtml(assets.error.message)}</p>`

  if (projectMap.ok && !projectMap.value.project) {
    sections.execution.renderResult((governance.ok && governance.value.contractVersion) || "-")
  }
}

// ============================================================================
// 认证与用户管理
// ============================================================================

let authMode = "login" // "login" or "register"

function showAuthScreen() {
  $("#auth-screen").style.display = "flex"
  $("#main-shell").style.display = "none"
}

function showMainShell() {
  $("#auth-screen").style.display = "none"
  $("#main-shell").style.display = "block"
  $("#current-user").textContent = auth.user ? `${auth.user.username} (${auth.user.role})${auth.tenant ? " @ " + auth.tenant.name : ""}` : ""
  // 本地模式（非 SaaS）隐藏用户管理导航，避免 /v1/users 不可用时仍可见
  const navUsers = $("#nav-users")
  if (navUsers) navUsers.style.display = auth.isSaaS ? "" : "none"
  // SaaS 模式才显示订阅与计费标签
  const navBilling = $("#nav-billing")
  if (navBilling) navBilling.style.display = auth.isSaaS ? "" : "none"
}

function switchAuthMode() {
  authMode = authMode === "login" ? "register" : "login"
  $("#auth-title").textContent = authMode === "login" ? "登录" : "注册"
  $("#auth-submit").textContent = authMode === "login" ? "登录" : "注册"
  $("#auth-switch-text").textContent = authMode === "login" ? "没有账号？" : "已有账号？"
  $("#auth-switch-link").textContent = authMode === "login" ? "注册" : "登录"
  $("#auth-role-field").style.display = authMode === "register" ? "block" : "none"
  $("#auth-hint").textContent = authMode === "register" ? "第一个注册的用户将自动成为管理员" : ""
  $("#auth-error").textContent = ""
}

async function handleAuthSubmit(event) {
  event.preventDefault()
  const tenantName = $("#auth-tenant").value.trim()
  const username = $("#auth-username").value.trim()
  const password = $("#auth-password").value
  const role = $("#auth-role").value
  $("#auth-error").textContent = ""

  try {
    if (auth.isSaaS) {
      if (authMode === "register") {
        if (!tenantName) { $("#auth-error").textContent = "租户名称必填"; return }
        await api.saasRegister(tenantName, username, password)
      }
      if (!tenantName) { $("#auth-error").textContent = "租户名称必填"; return }
      const result = await api.saasLogin(tenantName, username, password)
      auth.token = result.token
      auth.user = result.user
      auth.tenant = result.tenant
    } else {
      if (authMode === "register") {
        await api.register(username, password, role)
      }
      const result = await api.login(username, password)
      auth.token = result.token
      auth.user = result.user
    }
    showMainShell()
    nav.showSection("overview")
  } catch (error) {
    $("#auth-error").textContent = error.message
  }
}

async function handleLogout() {
  try { auth.isSaaS ? await api.saasLogout() : await api.logout() } catch { /* ignore */ }
  auth.clear()
  showAuthScreen()
}

// 用户管理事件
async function handleAddUser(event) {
  event.preventDefault()
  const username = $("#new-user-username").value.trim()
  const password = $("#new-user-password").value
  const role = $("#new-user-role").value
  try {
    auth.isSaaS ? await api.saasCreateUser(username, password, role) : await api.createUser(username, password, role)
    $("#add-user-form").reset()
    await sections.users.loadList()
  } catch (error) {
    alert("添加用户失败：" + error.message)
  }
}

async function handleUserAction(event) {
  const button = event.target.closest("button[data-action]")
  if (!button) return
  const { action, id, username, active } = button.dataset
  const apiCall = auth.isSaaS ? {
    role: (r) => api.saasSetUserRole(id, r),
    toggle: (a) => api.saasSetUserActive(id, a),
    reset: (p) => api.saasResetUserPassword(id, p),
    delete: () => api.saasDeleteUser(id),
  } : {
    role: (r) => api.setUserRole(id, r),
    toggle: (a) => api.setUserActive(id, a),
    reset: (p) => api.resetUserPassword(id, p),
    delete: () => api.deleteUser(id),
  }

  if (action === "role") {
    const newRole = prompt(`设置用户 "${username}" 的角色 (admin/operator/viewer):`, "operator")
    if (newRole) { try { await apiCall.role(newRole); await sections.users.loadList() } catch (e) { alert("失败：" + e.message) } }
  } else if (action === "toggle") {
    try { await apiCall.toggle(active === "true" ? false : true); await sections.users.loadList() } catch (e) { alert("失败：" + e.message) }
  } else if (action === "reset") {
    const p = prompt(`为用户 "${username}" 设置新密码:`, "")
    if (p) { try { await apiCall.reset(p); alert("密码已重置") } catch (e) { alert("失败：" + e.message) } }
  } else if (action === "delete") {
    if (confirm(`确定删除用户 "${username}"？`)) { try { await apiCall.delete(); await sections.users.loadList() } catch (e) { alert("失败：" + e.message) } }
  }
}

async function handleChangePassword(event) {
  event.preventDefault()
  const oldPassword = $("#old-password").value
  const newPassword = $("#new-password").value
  try {
    auth.isSaaS ? await api.saasChangePassword(oldPassword, newPassword) : await api.changePassword(oldPassword, newPassword)
    $("#password-result").textContent = "密码修改成功，请重新登录"
    $("#change-password-form").reset()
    setTimeout(() => { auth.clear(); showAuthScreen() }, 1500)
  } catch (error) {
    $("#password-result").textContent = "修改失败：" + error.message
  }
}

// ============================================================================
// 初始化
// ============================================================================

nav.init()

// 认证事件
$("#auth-form").addEventListener("submit", handleAuthSubmit)
$("#auth-switch-link").addEventListener("click", (e) => { e.preventDefault(); switchAuthMode() })
$("#logout-btn").addEventListener("click", handleLogout)

// 用户管理事件
$("#add-user-form").addEventListener("submit", handleAddUser)
$("#refresh-users").addEventListener("click", () => sections.users.loadList())
$("#users-rows").addEventListener("click", handleUserAction)
$("#change-password-form").addEventListener("submit", handleChangePassword)

// 计费事件
$("#refresh-usage").addEventListener("click", () => sections.billing.loadUsage())
$("#plans-grid").addEventListener("click", async (e) => {
  const btn = e.target.closest("[data-upgrade]")
  if (!btn) return
  const plan = btn.dataset.upgrade
  if (!confirm(`确定升级到 ${plan} 套餐？将创建模拟支付订单。`)) return
  try {
    const result = await api.saasUpgrade(plan, "mock")
    alert(`支付订单已创建！\n订单ID: ${result.payment.id}\n金额: ¥${(result.payment.amount / 100).toFixed(2)}\n请在支付记录中点击"确认(Mock)"完成支付。`)
    sections.billing.render()
  } catch (err) { alert("升级失败：" + err.message) }
})
$("#payments-rows").addEventListener("click", async (e) => {
  const btn = e.target.closest("[data-confirm-payment]")
  if (!btn) return
  try {
    await api.saasConfirmPayment(btn.dataset.confirmPayment)
    alert("支付已确认，订阅已激活！")
    sections.billing.render()
  } catch (err) { alert("确认失败：" + err.message) }
})

// 检测 SaaS 模式（尝试调用公开的 /v1/saas/plans）
async function detectAuthMode() {
  try {
    await api.saasPlans()
    auth.mode = "saas"
  } catch {
    auth.mode = "local"
  }
}

// 登录状态检查
detectAuthMode().then(() => {
  if (auth.isLoggedIn) {
    showMainShell()
  } else {
    showAuthScreen()
  }
})
refresh()

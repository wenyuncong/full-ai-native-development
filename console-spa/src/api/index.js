// 端点封装：路径与参数完全对齐冻结契约 api-contract.md v1
// 偏差说明见 前端说明.md：
//   - 核心治理接口实际返回裸 JSON（非信封），由 client.js 双形态解析；
//   - GET /v1/assets（契约）实际注册路径为 GET /v1/assets/sources，前端按真实路径调用；
//   - GET /v1/audit 实际仅支持 limit 参数（无 page），前端拉取后客户端分页。
import { request, normalizeList } from './client'

// ---------- 系统与治理（两模式通用） ----------
export const health = () => request('/healthz', { auth: false })

export const projectMap = () => request('/v1/project-map')

export const capabilities = () => request('/v1/capabilities')

export const governanceStatus = () => request('/v1/governance/status')

export const auditList = async ({ limit = 100 } = {}) => {
  const [raw, capabilityPayload] = await Promise.all([
    request('/v1/audit', { query: { limit } }),
    capabilities().catch(() => null)
  ])
  const capabilityByCommand = new Map((capabilityPayload?.items || []).map((item) => [
    item.command,
    item
  ]))
  const items = (raw?.items || []).map((record) => {
    const evidence = record.evidence || {}
    return {
      ...record,
      createdAt: record.createdAt || evidence.recordedAt,
      command: record.command || evidence.command,
      requiredRoles: record.requiredRoles || evidence.requiredRoles || capabilityByCommand.get(evidence.command)?.requiredRoles || [],
      executionId: record.executionId || evidence.executionId,
      chainSequence: record.chainSequence || evidence.chainSequence,
      hash: record.hash || evidence.chainHash,
      prevHash: record.prevHash || evidence.previousChainHash,
      result: typeof record.result === 'string'
        ? record.result
        : record.result?.message || evidence.executionId || ''
    }
  })
  return { ...raw, items }
}

export const auditChain = () => request('/v1/audit/chain')

export const hosts = () => request('/v1/hosts')

export const assetSources = () => request('/v1/assets/sources')

// ---------- 任务 / 调度 / 审批（治理） ----------
export const missions = () => request('/v1/missions')

export const createMission = (payload) => request('/v1/missions', { method: 'POST', body: payload })

export const missionDetail = (missionId) => request(`/v1/missions/${encodeURIComponent(missionId)}`)

export const missionEvents = (missionId) => request(`/v1/missions/${encodeURIComponent(missionId)}/events`)

export const missionTaskGraphs = (missionId) =>
  request(`/v1/missions/${encodeURIComponent(missionId)}/taskgraphs`)

export const missionTaskRuns = async (missionId) => {
  const raw = await request(`/v1/missions/${encodeURIComponent(missionId)}/task-runs`)
  return {
    ...raw,
    items: (raw?.items || []).map((run) => ({
      ...run,
      executor: run.executor || run.assignee || run.workerRef,
      createdAt: run.createdAt || run.claimedAt || run.startedAt
    }))
  }
}

export const missionReviewRecords = async (missionId) => {
  const raw = await request(`/v1/missions/${encodeURIComponent(missionId)}/review-records`)
  const items = raw?.reviewDecisions || raw?.items || []
  return {
    items: items.map((record) => ({
      ...record,
      recordId: record.recordId || record.reviewDecisionId,
      taskRunId: record.taskRunId || record.reviewTaskRunId,
      decidedBy: record.decidedBy || record.reviewerRef,
      decidedAt: record.decidedAt || record.recordedAt,
      kind: record.kind || record.type || 'review'
    }))
  }
}

// ---------- 认证 ----------
export const authCapabilities = () =>
  request('/v1/auth/capabilities', { auth: false })

export const localLogin = (subject) =>
  request('/v1/auth/login', { method: 'POST', auth: false, body: { subject } })

export const localRegister = (username, password, role) =>
  request('/v1/auth/register', { method: 'POST', auth: false, body: { username, password, role } })

export const localLogout = (token) =>
  request('/v1/auth/logout', { method: 'POST', auth: false, body: { token } })

export const saasRegister = (tenantName, username, password) =>
  request('/v1/saas/register', { method: 'POST', auth: false, body: { tenantName, username, password } })

export const saasLogin = (tenantName, username, password) =>
  request('/v1/saas/login', { method: 'POST', auth: false, body: { tenantName, username, password } })

export const saasLogout = () => request('/v1/saas/logout', { method: 'POST' })

export const saasChangePassword = (oldPassword, newPassword) =>
  request('/v1/saas/change', { method: 'POST', body: { oldPassword, newPassword } })

// ---------- 解释层任务包（TaskPack，契约 taskpack-contract.md v1） ----------
export const taskpackGenerate = (payload) =>
  request('/v1/taskpack/generate', { method: 'POST', body: payload })

export const taskpackList = (params) => request('/v1/taskpack', { query: params })

export const taskpackDetail = (id) => request(`/v1/taskpack/${encodeURIComponent(id)}`)

export const taskpackUpdate = (id, payload) =>
  request(`/v1/taskpack/${encodeURIComponent(id)}`, { method: 'PUT', body: payload })

export const taskpackTemplates = () => request('/v1/taskpack/templates')

export const taskpackDomainMap = () => request('/v1/taskpack/domain-map')

export const taskpackComplete = (payload) =>
  request('/v1/taskpack/complete', { method: 'POST', body: payload })

export const taskpackEnqueue = (id) =>
  request(`/v1/taskpack/${encodeURIComponent(id)}/enqueue`, { method: 'POST' })

// ---------- SaaS 管理 ----------
export const saasStatus = async () => {
  const raw = await request('/v1/saas/status')
  return { ...raw, ...(raw?.session || {}) }
}

export const saasPlans = () => request('/v1/saas/plans', { auth: false })

export const saasTenant = () => request('/v1/saas/tenant')

export const saasUsers = (params) => request('/v1/saas/users', { query: params })

export const saasCreateUser = (payload) => request('/v1/saas/users', { method: 'POST', body: payload })

export const saasUpdateUser = (id, payload) =>
  request(`/v1/saas/users/${encodeURIComponent(id)}`, { method: 'PUT', body: payload })

export const saasDeleteUser = (id) => request(`/v1/saas/users/${encodeURIComponent(id)}`, { method: 'DELETE' })

export const saasSubscription = () => request('/v1/saas/subscription')

export const saasUpgrade = (plan) =>
  request('/v1/saas/subscription/upgrade', { method: 'POST', body: { plan } })

export const saasCancelSubscription = () =>
  request('/v1/saas/subscription/cancel', { method: 'POST' })

export const saasPayments = (params) => request('/v1/saas/payments', { query: params })

export const saasCreatePayment = (payload) =>
  request('/v1/saas/payments', { method: 'POST', body: payload })

export const saasConfirmPayment = (id) =>
  request(`/v1/saas/payments/${encodeURIComponent(id)}/confirm`, { method: 'POST' })

export const saasQuotas = () => request('/v1/saas/quotas')

export const saasSetQuota = (payload) =>
  request('/v1/saas/quotas', { method: 'PUT', body: payload })

export const saasUsage = () => request('/v1/saas/usage')

export { normalizeList }

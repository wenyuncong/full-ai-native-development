// 平台超管端点封装（base /v1/platform，按 platform-contract.md v1 对接）
import { platformRequest } from './platformClient'

// ---------- 引导与认证 ----------
export function platformLogin(username, password) {
  return platformRequest('/v1/platform/login', {
    method: 'POST',
    body: { username, password },
    auth: false
  })
}

export function platformLogout() {
  return platformRequest('/v1/platform/logout', { method: 'POST' })
}

export function platformStatus() {
  return platformRequest('/v1/platform/status')
}

// ---------- 运营指标 ----------
export function platformMetrics() {
  return platformRequest('/v1/platform/metrics')
}

// ---------- 租户治理 ----------
export function platformTenants(params = {}) {
  return platformRequest('/v1/platform/tenants', { query: params })
}

export function platformCreateTenant(body) {
  return platformRequest('/v1/platform/tenants', { method: 'POST', body })
}

export function platformTenantDetail(id) {
  return platformRequest(`/v1/platform/tenants/${id}`)
}

export function platformSuspendTenant(id) {
  return platformRequest(`/v1/platform/tenants/${id}/suspend`, { method: 'POST' })
}

export function platformResumeTenant(id) {
  return platformRequest(`/v1/platform/tenants/${id}/resume`, { method: 'POST' })
}

export function platformBanTenant(id) {
  return platformRequest(`/v1/platform/tenants/${id}/ban`, { method: 'POST' })
}

export function platformSetTenantPlan(id, plan) {
  return platformRequest(`/v1/platform/tenants/${id}/plan`, { method: 'POST', body: { plan } })
}

export function platformSetTenantQuota(id, body) {
  return platformRequest(`/v1/platform/tenants/${id}/quota`, { method: 'POST', body })
}

// ---------- 支付监管 ----------
export function platformPayments(params = {}) {
  return platformRequest('/v1/platform/payments', { query: params })
}

// ---------- 平台审计 ----------
export function platformAudit(params = {}) {
  return platformRequest('/v1/platform/audit', { query: params })
}

// ---------- 平台管理员 ----------
export function platformAdmins() {
  return platformRequest('/v1/platform/admins')
}

// 预置套餐（首期只读展示，后端未提供套餐查询端点）
export const PRESET_PLANS = [
  {
    code: 'free',
    name: '免费版',
    price: 0,
    desc: '面向个人开发者与小规模验证，包含核心治理与单工作区能力。',
    quotas: { 月度任务包: '50', 审计链存储: '100MB', 并发任务: '1' },
    highlights: ['任务包生成', '审计链记录', '领域地图读取', '社区支持']
  },
  {
    code: 'standard',
    name: '标准版',
    price: 9900,
    desc: '面向团队协作，包含多工作区、计费与运营监控能力。',
    quotas: { 月度任务包: '1,000', 审计链存储: '10GB', 并发任务: '5' },
    highlights: ['免费版全部能力', '多租户工作区', '用量与配额监控', '邮件支持']
  },
  {
    code: 'pro',
    name: '专业版',
    price: 29900,
    desc: '面向企业级客户，包含专属配额、优先支持与 SLA。',
    quotas: { 月度任务包: '10,000', 审计链存储: '100GB', 并发任务: '20' },
    highlights: ['标准版全部能力', '专属配额与调优', 'SSO 集成', '7×24 优先支持']
  }
]

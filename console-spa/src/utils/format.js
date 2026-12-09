// 格式化与展示工具

/** UTC ISO8601 → 本地可读时间；空值返回占位符 */
export function formatTime(value, fallback = '-') {
  if (!value) return fallback
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return fallback
  return date.toLocaleString('zh-CN', { hour12: false })
}

/** 金额（分）→ 人民币字符串 */
export function formatMoney(cents, currency = 'CNY') {
  if (cents === null || cents === undefined) return '-'
  const num = Number(cents) / 100
  const symbol = currency === 'CNY' ? '¥' : `${currency} `
  return `${symbol}${num.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`
}

/** 用量百分比：limit 为 0/空视为无限 */
export function usagePercent(amount, limit) {
  if (!limit) return null
  const pct = Math.round((Number(amount) / Number(limit)) * 100)
  return Math.min(pct, 999)
}

export const PLAN_LABELS = {
  free: '免费版',
  standard: '标准版',
  pro: '专业版',
  enterprise: '企业版'
}

export const ROLE_LABELS = {
  admin: '管理员',
  operator: '操作员',
  viewer: '只读用户',
  developer: '开发者'
}

export const STATUS_LABELS = {
  active: '启用',
  suspended: '已停用',
  canceled: '已取消',
  past_due: '逾期',
  pending: '待处理',
  confirmed: '已确认',
  accepted: '已接受',
  succeeded: '已成功',
  failed: '失败',
  refunded: '已退款'
}

export function statusLabel(value) {
  if (!value) return '-'
  return STATUS_LABELS[value] || value
}

export function roleLabel(value) {
  return ROLE_LABELS[value] || value || '-'
}

export function planLabel(value) {
  return PLAN_LABELS[value] || value || '-'
}

/** 审计链校验汇总文案 */
export function chainSummary(chain) {
  if (!chain) return '链校验：无数据'
  if (chain.valid) {
    const legacy = chain.legacyRecords || 0
    return `链完整 · ${chain.records || 0} 条${legacy ? ` · 遗留 ${legacy} 条` : ''}`
  }
  return `链异常 · ${chain.failure || '需要检查'}`
}

/** 状态→Element Plus tag 类型 */
export function tagType(value) {
  const v = String(value || '').toLowerCase()
  if (['ok', 'active', 'confirmed', 'approved', 'accepted', 'done', 'completed', 'succeeded', 'success', 'valid', 'true'].includes(v)) return 'success'
  if (['pending', 'scheduled', 'queued', 'running', 'started', 'awaiting', 'processing'].includes(v)) return 'warning'
  if (['failed', 'rejected', 'denied', 'error', 'suspended', 'past_due', 'canceled', 'invalid', 'false'].includes(v)) return 'danger'
  if (['info', 'legacy', 'unknown'].includes(v)) return 'info'
  return 'primary'
}

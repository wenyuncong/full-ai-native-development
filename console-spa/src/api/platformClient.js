// 平台超管端 API 客户端（独立于租户端 client.js）
// 契约：平台端点 base /v1/platform，信封 {code,message,data}；fail-closed，
// 平台令牌与租户令牌互不通用。401 清平台会话并跳平台登录页。
import { usePlatformAuthStore } from '../stores/platformAuth'

const TOKEN_KEY = 'kernel-platform.auth.token'

export class PlatformApiError extends Error {
  constructor(message, { code = null, status = null, kind = 'generic' } = {}) {
    super(message)
    this.name = 'PlatformApiError'
    this.code = code
    this.status = status
    this.kind = kind
  }
}

function authToken() {
  return localStorage.getItem(TOKEN_KEY) || ''
}

function buildQuery(query) {
  if (!query) return ''
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null || value === '') continue
    params.append(key, String(value))
  }
  const qs = params.toString()
  return qs ? `?${qs}` : ''
}

async function parseJson(response) {
  try {
    return await response.json()
  } catch {
    return null
  }
}

function unwrapPayload(body) {
  if (!body || typeof body !== 'object' || Array.isArray(body)) return body
  if ('code' in body && 'message' in body && 'data' in body) {
    if (body.code === 0) return body.data
    throw new PlatformApiError(body.message || '请求失败', { code: body.code })
  }
  return body
}

export async function platformRequest(path, options = {}) {
  const { method = 'GET', body, query, auth = true, headers = {} } = options

  const url = path + buildQuery(query)
  const requestHeaders = { ...headers }
  if (auth) {
    const token = authToken()
    if (token) requestHeaders.Authorization = `Bearer ${token}`
  }
  if (body !== undefined && !requestHeaders['Content-Type']) {
    requestHeaders['Content-Type'] = 'application/json'
  }

  let response
  try {
    response = await fetch(url, {
      method,
      headers: requestHeaders,
      body: body !== undefined ? JSON.stringify(body) : undefined
    })
  } catch (error) {
    throw new PlatformApiError('无法连接网关，请确认服务已启动', { kind: 'network' })
  }

  const raw = await parseJson(response)

  if (!response.ok) {
    const message = raw?.message || raw?.error || `请求失败 (HTTP ${response.status})`
    const code = raw?.code
    const isAuthFailure =
      response.status === 401 ||
      code === 40101 ||
      code === 'AUTHENTICATION_REQUIRED' ||
      code === 'AUTHENTICATION_REJECTED'

    if (isAuthFailure) {
      const store = usePlatformAuthStore()
      store.clear()
      window.dispatchEvent(new CustomEvent('platform-auth:expired'))
      throw new PlatformApiError('平台登录状态已失效，请重新登录', { code, status: response.status, kind: 'auth' })
    }
    // 平台端未引导（503）：给出可读提示
    if (response.status === 503) {
      throw new PlatformApiError(message || '平台端未引导或暂不可用', { code, status: response.status, kind: 'http' })
    }
    throw new PlatformApiError(message, { code, status: response.status, kind: 'http' })
  }

  return unwrapPayload(raw)
}

/**
 * 平台分页归一化：契约 {list,total,page,pageSize}，兼容 {items} 与裸数组。
 */
export function normalizePlatformList(payload) {
  if (Array.isArray(payload)) {
    return { list: payload, total: payload.length, page: 1, pageSize: payload.length }
  }
  if (!payload || typeof payload !== 'object') {
    return { list: [], total: 0, page: 1, pageSize: 20 }
  }
  if (Array.isArray(payload.list)) {
    return {
      list: payload.list,
      total: payload.total ?? payload.list.length,
      page: payload.page ?? 1,
      pageSize: payload.pageSize ?? payload.list.length
    }
  }
  if (Array.isArray(payload.items)) {
    return {
      list: payload.items,
      total: payload.total ?? payload.items.length,
      page: payload.page ?? 1,
      pageSize: payload.pageSize ?? payload.items.length
    }
  }
  return { list: [], total: 0, page: 1, pageSize: 20 }
}

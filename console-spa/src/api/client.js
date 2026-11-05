// 统一 API 客户端
// 契约：SaaS 接口套统一信封 {code,message,data}（成功 code=0，错误为数字码）；
// 实际网关中核心治理接口返回裸 JSON（{items:...} 等，错误为字符串码+HTTP 状态）。
// 本客户端做双形态兼容解析：优先识别信封，非信封视为裸数据。
import { useAuthStore } from '../stores/auth'

const TOKEN_KEY = 'kernel-saas.auth.token'

export class ApiError extends Error {
  constructor(message, { code = null, status = null, retryable = false, kind = 'generic' } = {}) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
    this.retryable = retryable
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

/**
 * 解析响应体：信封 → data；裸数据 → 原样返回。
 */
function unwrapPayload(body) {
  if (!body || typeof body !== 'object' || Array.isArray(body)) return body
  if ('code' in body && 'message' in body && 'data' in body) {
    if (body.code === 0) return body.data
    throw new ApiError(body.message || '请求失败', { code: body.code })
  }
  return body
}

export async function request(path, options = {}) {
  const {
    method = 'GET',
    body,
    query,
    auth = true,
    headers = {},
    signal
  } = options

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
      body: body !== undefined ? JSON.stringify(body) : undefined,
      signal
    })
  } catch (error) {
    if (error.name === 'AbortError') throw error
    throw new ApiError('无法连接网关，请确认服务已启动', { kind: 'network' })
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
    const isQuotaFailure =
      response.status === 429 ||
      code === 42901 ||
      code === 'RATE_LIMITED'

    if (isAuthFailure) {
      const authStore = useAuthStore()
      authStore.clear()
      window.dispatchEvent(new CustomEvent('auth:expired'))
      throw new ApiError('登录状态已失效，请重新登录', { code, status: response.status, kind: 'auth' })
    }
    if (response.status === 405) {
      throw new ApiError('当前后端不支持该登录方式，请使用页面提供的登录模式', {
        code,
        status: response.status,
        kind: 'http'
      })
    }
    if (isQuotaFailure) {
      throw new ApiError(message || '已达配额/限流限制', { code, status: response.status, retryable: true, kind: 'quota' })
    }
    throw new ApiError(message, { code, status: response.status, kind: 'http' })
  }

  return unwrapPayload(raw)
}

/**
 * 分页数据归一化：兼容契约 {list,total,page,pageSize} 与核心接口 {items} 与裸数组。
 */
export function normalizeList(payload) {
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

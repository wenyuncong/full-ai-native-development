import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

const TOKEN_KEY = 'kernel-saas.auth.token'
const USER_KEY = 'kernel-saas.auth.user'
const MODE_KEY = 'kernel-saas.auth.mode'

function readJson(key, fallback) {
  try {
    const raw = localStorage.getItem(key)
    return raw ? JSON.parse(raw) : fallback
  } catch {
    return fallback
  }
}

function writeJson(key, value) {
  if (value === null || value === undefined) {
    localStorage.removeItem(key)
  } else {
    localStorage.setItem(key, JSON.stringify(value))
  }
}

export const useAuthStore = defineStore('auth', () => {
  const token = ref(localStorage.getItem(TOKEN_KEY) || '')
  const mode = ref(localStorage.getItem(MODE_KEY) || 'local')
  const user = ref(readJson(USER_KEY, null))

  const isLoggedIn = computed(() => !!token.value)
  const isSaaS = computed(() => mode.value === 'saas')
  const isAdmin = computed(() => {
    if (mode.value === 'local') return true
    return user.value?.role === 'admin'
  })
  const displayName = computed(() => {
    if (!user.value) return ''
    if (mode.value === 'local') return user.value.subject || '本地开发者'
    return `${user.value.tenantName || user.value.tenantId || ''} · ${user.value.username || ''}`
  })

  function setSession(session) {
    token.value = session.token || ''
    mode.value = session.mode || 'local'
    const info = { ...session }
    delete info.token
    user.value = info
    localStorage.setItem(TOKEN_KEY, token.value)
    localStorage.setItem(MODE_KEY, mode.value)
    writeJson(USER_KEY, user.value)
  }

  function clear() {
    token.value = ''
    mode.value = 'local'
    user.value = null
    localStorage.removeItem(TOKEN_KEY)
    localStorage.removeItem(MODE_KEY)
    localStorage.removeItem(USER_KEY)
  }

  return { token, mode, user, isLoggedIn, isSaaS, isAdmin, displayName, setSession, clear }
})

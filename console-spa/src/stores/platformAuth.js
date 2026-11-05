import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

// 平台超管会话：localStorage 键与租户端完全隔离，会话不可混用
const TOKEN_KEY = 'kernel-platform.auth.token'
const USER_KEY = 'kernel-platform.auth.user'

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

export const usePlatformAuthStore = defineStore('platformAuth', () => {
  const token = ref(localStorage.getItem(TOKEN_KEY) || '')
  const user = ref(readJson(USER_KEY, null))

  const isLoggedIn = computed(() => !!token.value)
  const displayName = computed(() => user.value?.username || '平台管理员')

  function setSession(session) {
    token.value = session.token || ''
    const info = { ...session }
    delete info.token
    user.value = info
    localStorage.setItem(TOKEN_KEY, token.value)
    writeJson(USER_KEY, user.value)
  }

  function clear() {
    token.value = ''
    user.value = null
    localStorage.removeItem(TOKEN_KEY)
    localStorage.removeItem(USER_KEY)
  }

  return { token, user, isLoggedIn, displayName, setSession, clear }
})

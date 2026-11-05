<template>
  <router-view />
</template>

<script setup>
// 应用根组件：认证过期事件由 API 客户端派发，这里统一清态并回登录页
import { onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from './stores/auth'

const router = useRouter()
const auth = useAuthStore()

function handleAuthExpired() {
  auth.clear()
  if (router.currentRoute.value.name !== 'login') {
    router.replace({ name: 'login' })
  }
}

onMounted(() => window.addEventListener('auth:expired', handleAuthExpired))
onUnmounted(() => window.removeEventListener('auth:expired', handleAuthExpired))
</script>

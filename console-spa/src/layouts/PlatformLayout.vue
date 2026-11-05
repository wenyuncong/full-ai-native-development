<template>
  <div class="app-shell">
    <!-- 深色侧边导航（平台端） -->
    <aside class="app-sidebar">
      <div class="sidebar-brand">
        <span class="brand-mark">
          <el-icon :size="18"><Setting /></el-icon>
        </span>
        <div>
          <div class="brand-name">平台运营后台</div>
          <div class="brand-sub">Platform Admin · 超管端</div>
        </div>
      </div>

      <nav class="sidebar-nav">
        <div class="nav-group-label">平台运营</div>
        <router-link
          v-for="item in navItems"
          :key="item.path"
          :to="{ name: item.name }"
          class="nav-item"
          :class="{ active: route.name === item.name }"
        >
          <el-icon><component :is="item.icon" /></el-icon>
          <span>{{ item.label }}</span>
        </router-link>
      </nav>

      <div class="sidebar-footer">
        <div class="sidebar-user">
          <span class="user-avatar">{{ avatarText }}</span>
          <div class="user-meta">
            <div class="user-name">{{ platform.displayName }}</div>
            <div class="user-role">平台管理员</div>
          </div>
        </div>
        <el-button size="small" plain style="width: 100%" @click="handleLogout">
          <el-icon style="margin-right: 6px"><SwitchButton /></el-icon>退出登录
        </el-button>
      </div>
    </aside>

    <!-- 浅色工作区 -->
    <div class="app-main">
      <header class="app-header">
        <div>
          <div class="header-title">{{ route.meta.title || '平台运营' }}</div>
          <div class="header-breadcrumb">Platform Admin · 平台超管端</div>
        </div>
        <div class="header-actions">
          <span class="health-pill" :class="healthClass">
            <span class="dot"></span>{{ healthText }}
          </span>
          <span class="mode-badge">
            <span class="dot"></span>平台模式
          </span>
        </div>
      </header>

      <main class="app-content">
        <router-view />
      </main>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { usePlatformAuthStore } from '../stores/platformAuth'
import { platformLogout, platformStatus } from '../api/platform'

const route = useRoute()
const router = useRouter()
const platform = usePlatformAuthStore()

const navItems = [
  { name: 'platform-dashboard', path: '/platform/dashboard', label: '运营看板', icon: 'Odometer' },
  { name: 'platform-tenants', path: '/platform/tenants', label: '租户治理', icon: 'OfficeBuilding' },
  { name: 'platform-plans', path: '/platform/plans', label: '套餐管理', icon: 'Goods' },
  { name: 'platform-payments', path: '/platform/payments', label: '支付监管', icon: 'Money' },
  { name: 'platform-audit', path: '/platform/audit', label: '平台审计', icon: 'Notebook' }
]

const avatarText = computed(() => {
  const name = platform.displayName || 'P'
  return name.trim().charAt(0).toUpperCase()
})

const healthStatus = ref('checking')
let healthTimer = null
const healthClass = computed(() => (healthStatus.value === 'ok' ? 'ok' : healthStatus.value === 'error' ? 'error' : ''))
const healthText = computed(() => {
  if (healthStatus.value === 'ok') return '平台会话有效'
  if (healthStatus.value === 'error') return '会话失效'
  return '校验中…'
})

async function checkHealth() {
  try {
    await platformStatus()
    healthStatus.value = 'ok'
  } catch {
    healthStatus.value = 'error'
  }
}

async function handleLogout() {
  try {
    await platformLogout()
  } catch {
    // 退出失败不阻塞本地清态
  }
  platform.clear()
  router.replace({ name: 'platform-login' })
}

onMounted(() => {
  checkHealth()
  healthTimer = setInterval(checkHealth, 30000)
})
onUnmounted(() => {
  if (healthTimer) clearInterval(healthTimer)
})
</script>

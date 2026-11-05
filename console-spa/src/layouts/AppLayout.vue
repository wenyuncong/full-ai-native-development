<template>
  <div class="app-shell">
    <!-- 深色侧边导航 -->
    <aside class="app-sidebar">
      <div class="sidebar-brand">
        <span class="brand-mark">
          <el-icon :size="18"><Cpu /></el-icon>
        </span>
        <div>
          <div class="brand-name">治理控制台</div>
          <div class="brand-sub">AI Development Kernel</div>
        </div>
      </div>

      <nav class="sidebar-nav">
        <template v-for="group in navGroups" :key="group.label">
          <div class="nav-group-label">{{ group.label }}</div>
          <router-link
            v-for="item in group.items"
            :key="item.path"
            :to="{ name: item.name }"
            class="nav-item"
            :class="{ active: route.name === item.name }"
          >
            <el-icon><component :is="item.icon" /></el-icon>
            <span>{{ item.label }}</span>
          </router-link>
        </template>
      </nav>

      <div class="sidebar-footer">
        <div class="sidebar-user">
          <span class="user-avatar">{{ avatarText }}</span>
          <div class="user-meta">
            <div class="user-name">{{ auth.displayName || '未登录' }}</div>
            <div class="user-role">{{ roleText }}</div>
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
          <div class="header-title">{{ route.meta.title || '治理控制台' }}</div>
          <div class="header-breadcrumb">AI Development Kernel · 企业级治理</div>
        </div>
        <div class="header-actions">
          <span class="health-pill" :class="healthClass">
            <span class="dot"></span>{{ healthText }}
          </span>
          <span class="mode-badge" :class="{ local: !auth.isSaaS }">
            <span class="dot"></span>{{ auth.isSaaS ? 'SaaS 模式' : '本地模式' }}
          </span>
          <el-dropdown @command="handleUserCommand">
            <span style="cursor: pointer; display: inline-flex; align-items: center; gap: 6px; color: var(--slate-600)">
              <el-icon><User /></el-icon>
              <span style="font-size: 13px">{{ auth.displayName }}</span>
              <el-icon><ArrowDown /></el-icon>
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="password" v-if="auth.isSaaS">修改密码</el-dropdown-item>
                <el-dropdown-item command="logout" divided>退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>

      <main class="app-content">
        <router-view />
      </main>
    </div>

    <!-- 修改密码弹窗（SaaS） -->
    <el-dialog v-model="passwordVisible" title="修改密码" width="420px" :close-on-click-modal="false">
      <el-form ref="passwordFormRef" :model="passwordForm" :rules="passwordRules" label-position="top">
        <el-form-item label="当前密码" prop="oldPassword">
          <el-input v-model="passwordForm.oldPassword" type="password" show-password autocomplete="off" />
        </el-form-item>
        <el-form-item label="新密码" prop="newPassword">
          <el-input v-model="passwordForm.newPassword" type="password" show-password autocomplete="off" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="passwordVisible = false">取消</el-button>
        <el-button type="primary" :loading="changingPassword" @click="submitPassword">确认修改</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '../stores/auth'
import { health, saasLogout, localLogout, saasChangePassword } from '../api'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

const navGroups = computed(() => {
  const governance = [
    { name: 'overview', label: '总览', icon: 'Odometer' },
    { name: 'missions', label: '任务', icon: 'Tickets' },
    { name: 'scheduler', label: '调度', icon: 'Timer' },
    { name: 'approvals', label: '审批', icon: 'Stamp' },
    { name: 'audit', label: '审计链', icon: 'Notebook' },
    { name: 'taskpack', label: '任务包', icon: 'Box' },
    { name: 'domain-map', label: '领域地图', icon: 'Share' },
    { name: 'scorecards', label: '评分卡', icon: 'TrendCharts' },
    { name: 'hosts', label: 'Host', icon: 'Monitor' },
    { name: 'assets', label: '资产来源', icon: 'FolderOpened' }
  ]
  const saas = auth.isSaaS ? [
    { name: 'tenants', label: '租户管理', icon: 'OfficeBuilding', adminOnly: true },
    { name: 'users', label: '用户管理', icon: 'UserFilled', adminOnly: true },
    { name: 'subscription', label: '订阅管理', icon: 'CreditCard' },
    { name: 'billing', label: '计费与支付', icon: 'Money' },
    { name: 'quota', label: '用量与配额', icon: 'PieChart', adminOnly: true }
  ] : []
  const groups = [{ label: '治理', items: governance }]
  if (saas.length) {
    groups.push({
      label: 'SaaS 运营',
      items: saas.filter((item) => !item.adminOnly || auth.isAdmin)
    })
  }
  return groups
})

const roleText = computed(() => {
  if (!auth.user) return ''
  if (auth.isSaaS) {
    const map = { admin: '管理员', operator: '操作员', viewer: '只读用户' }
    return map[auth.user.role] || auth.user.role
  }
  const roles = auth.user?.roles || []
  return roles.includes('admin') ? '管理员' : (roles.join('、') || '开发者')
})

const avatarText = computed(() => {
  const name = auth.displayName || '客'
  return name.trim().charAt(0).toUpperCase()
})

// 健康检查
const healthStatus = ref('checking') // checking | ok | error
let healthTimer = null
const healthClass = computed(() => (healthStatus.value === 'ok' ? 'ok' : healthStatus.value === 'error' ? 'error' : ''))
const healthText = computed(() => {
  if (healthStatus.value === 'ok') return '网关正常'
  if (healthStatus.value === 'error') return '网关异常'
  return '检查中…'
})

async function checkHealth() {
  try {
    await health()
    healthStatus.value = 'ok'
  } catch {
    healthStatus.value = 'error'
  }
}

// 退出登录
async function handleLogout() {
  try {
    if (auth.isSaaS) {
      await saasLogout()
    } else if (auth.token) {
      await localLogout(auth.token)
    }
  } catch {
    // 退出失败不阻塞本地清态
  }
  auth.clear()
  router.replace({ name: 'login' })
}

// 修改密码
const passwordVisible = ref(false)
const passwordFormRef = ref()
const changingPassword = ref(false)
const passwordForm = ref({ oldPassword: '', newPassword: '' })
const passwordRules = {
  oldPassword: [{ required: true, message: '请输入当前密码', trigger: 'blur' }],
  newPassword: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 6, message: '新密码至少 6 位', trigger: 'blur' }
  ]
}

function handleUserCommand(command) {
  if (command === 'logout') handleLogout()
  if (command === 'password') {
    passwordForm.value = { oldPassword: '', newPassword: '' }
    passwordVisible.value = true
  }
}

async function submitPassword() {
  await passwordFormRef.value.validate()
  changingPassword.value = true
  try {
    await saasChangePassword(passwordForm.value.oldPassword, passwordForm.value.newPassword)
    ElMessage.success('密码修改成功，请重新登录')
    passwordVisible.value = false
    setTimeout(() => handleLogout(), 1200)
  } catch (err) {
    ElMessage.error(`修改失败：${err.message}`)
  } finally {
    changingPassword.value = false
  }
}

onMounted(() => {
  checkHealth()
  healthTimer = setInterval(checkHealth, 30000)
})
onUnmounted(() => {
  if (healthTimer) clearInterval(healthTimer)
})
</script>

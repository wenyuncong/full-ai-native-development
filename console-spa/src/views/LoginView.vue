<template>
  <div class="login-page">
    <div class="login-card">
      <div class="login-brand">
        <span class="brand-mark"><el-icon :size="18"><Cpu /></el-icon></span>
        <div>
          <h1>AI 开发治理控制台</h1>
          <div class="login-sub">企业级治理 · 审计链 · 多租户运营</div>
        </div>
      </div>

      <div v-if="modeSwitchVisible" class="mode-switch" role="tablist">
        <button :class="{ active: mode === 'local' }" @click="switchMode('local')">本地模式</button>
        <button :class="{ active: mode === 'saas' }" @click="switchMode('saas')">SaaS 租户</button>
      </div>

      <div v-if="capabilityLoading" class="cap-loading">
        <el-icon class="is-loading"><Loading /></el-icon>
        <span>正在识别网关认证模式…</span>
      </div>

      <template v-else>
      <!-- 本地软鉴权 -->
      <el-form v-if="mode === 'local'" ref="localFormRef" :model="localForm" :rules="localRules" label-position="top" @submit.prevent>
        <el-form-item label="开发者标识" prop="subject">
          <el-input v-model="localForm.subject" placeholder="例如：本地开发者" size="large" clearable @keyup.enter="submitLocal" />
        </el-form-item>
        <el-button type="primary" size="large" style="width: 100%" :loading="submitting" @click="submitLocal">
          进入本地模式
        </el-button>
        <p class="login-tip">
          本地软鉴权：仅需开发者标识即可进入，治理能力为只读。<br />
          对接 <code>POST /v1/auth/login</code>
        </p>
      </el-form>

      <!-- SaaS 租户登录 / 注册 -->
      <el-form v-else ref="saasFormRef" :model="saasForm" :rules="saasRules" label-position="top" @submit.prevent>
        <el-form-item label="租户名称" prop="tenantName">
          <el-input v-model="saasForm.tenantName" placeholder="租户名称" size="large" clearable @keyup.enter="submitSaas" />
        </el-form-item>
        <el-form-item label="用户名" prop="username">
          <el-input v-model="saasForm.username" placeholder="用户名" size="large" clearable @keyup.enter="submitSaas" />
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input v-model="saasForm.password" type="password" show-password placeholder="密码" size="large" @keyup.enter="submitSaas" />
        </el-form-item>
        <el-button type="primary" size="large" style="width: 100%" :loading="submitting" @click="submitSaas">
          {{ saasAction === 'login' ? '登录' : '注册租户' }}
        </el-button>
        <el-button text type="primary" size="small" style="width: 100%; margin-top: 8px" @click="toggleSaasAction">
          {{ saasAction === 'login' ? '还没有账号？注册新租户' : '已有账号？返回登录' }}
        </el-button>
        <p class="login-tip">
          SaaS 模式强制 Bearer 鉴权；注册首个用户将成为管理员。<br />
          对接 <code>POST /v1/saas/login</code> 与 <code>POST /v1/saas/register</code>
        </p>
      </el-form>
      </template>

      <el-alert
        v-if="errorText"
        :title="errorText"
        type="error"
        :closable="false"
        show-icon
        style="margin-top: 14px"
      />
    </div>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '../stores/auth'
import { authCapabilities, localLogin, saasLogin, saasRegister } from '../api'

const router = useRouter()
const auth = useAuthStore()

const mode = ref('local')
const saasAction = ref('login')
const submitting = ref(false)
const errorText = ref('')
const capabilityLoading = ref(true)
const modeSwitchVisible = ref(true)

onMounted(async () => {
  try {
    const caps = await authCapabilities()
    const modes = Array.isArray(caps?.modes) ? caps.modes : []
    if (modes.length === 1) {
      mode.value = modes[0]
      modeSwitchVisible.value = false
    } else if (modes.length > 1) {
      mode.value = caps.defaultMode || modes[0]
      modeSwitchVisible.value = true
    } else if (caps?.authMode === 'development') {
      // Development gateway auto-accepts every request; enter directly.
      auth.setSession({ token: 'dev-session', mode: 'local', subject: '开发者', roles: ['developer'] })
      router.replace({ name: 'overview' })
      return
    }
  } catch {
    // Capability probe failed: keep both modes as a manual fallback.
    modeSwitchVisible.value = true
  } finally {
    capabilityLoading.value = false
  }
})

const localFormRef = ref()
const localForm = reactive({ subject: '' })
const localRules = {
  subject: [{ required: true, message: '请输入开发者标识', trigger: 'blur' }]
}

const saasFormRef = ref()
const saasForm = reactive({ tenantName: '', username: '', password: '' })
const saasRules = {
  tenantName: [{ required: true, message: '请输入租户名称', trigger: 'blur' }],
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    { min: 6, message: '密码至少 6 位', trigger: 'blur' }
  ]
}

function switchMode(next) {
  mode.value = next
  errorText.value = ''
}

function toggleSaasAction() {
  saasAction.value = saasAction.value === 'login' ? 'register' : 'login'
  errorText.value = ''
}

async function submitLocal() {
  await localFormRef.value.validate()
  errorText.value = ''
  submitting.value = true
  try {
    const data = await localLogin(localForm.subject.trim())
    auth.setSession({ token: data.token, mode: 'local', subject: data.subject, roles: data.roles })
    ElMessage.success(`欢迎，${data.subject || '本地开发者'}`)
    router.replace({ name: 'overview' })
  } catch (err) {
    errorText.value = err.message
  } finally {
    submitting.value = false
  }
}

async function submitSaas() {
  await saasFormRef.value.validate()
  errorText.value = ''
  submitting.value = true
  try {
    if (saasAction.value === 'register') {
      await saasRegister(saasForm.tenantName.trim(), saasForm.username.trim(), saasForm.password)
      ElMessage.success('租户注册成功，请登录')
      saasAction.value = 'login'
      submitting.value = false
      return
    }
    const data = await saasLogin(saasForm.tenantName.trim(), saasForm.username.trim(), saasForm.password)
    auth.setSession({ token: data.token, mode: 'saas', tenantId: data.tenantId, tenantName: data.tenantName, username: data.username, role: data.role })
    ElMessage.success(`登录成功，${data.tenantName}`)
    router.replace({ name: 'overview' })
  } catch (err) {
    errorText.value = err.message
  } finally {
    submitting.value = false
  }
}
</script>

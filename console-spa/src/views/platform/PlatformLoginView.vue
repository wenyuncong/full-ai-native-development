<template>
  <div class="platform-login-wrap">
    <div class="platform-login-card">
      <div class="login-brand">
        <span class="brand-mark"><el-icon :size="22"><Setting /></el-icon></span>
        <h1>平台运营后台</h1>
        <p>Platform Admin · 平台超管端（与租户端隔离）</p>
      </div>

      <el-form
        ref="formRef"
        :model="form"
        :rules="rules"
        label-position="top"
        @keyup.enter="submit"
      >
        <el-form-item label="管理员账号" prop="username">
          <el-input v-model="form.username" placeholder="请输入平台管理员账号" autocomplete="username" :prefix-icon="User" />
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input v-model="form.password" type="password" show-password placeholder="请输入密码" autocomplete="current-password" :prefix-icon="Lock" />
        </el-form-item>
        <el-alert
          v-if="error"
          :title="error"
          type="error"
          :closable="false"
          show-icon
          style="margin-bottom: 14px"
        />
        <el-button type="primary" class="login-submit" :loading="loading" @click="submit">
          登录平台后台
        </el-button>
      </el-form>

      <div class="login-footer">
        平台会话与租户端互不通用；平台端点 fail-closed。
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, reactive } from 'vue'
import { useRouter } from 'vue-router'
import { User, Lock } from '@element-plus/icons-vue'
import { usePlatformAuthStore } from '../../stores/platformAuth'
import { platformLogin } from '../../api/platform'

const router = useRouter()
const platform = usePlatformAuthStore()

const formRef = ref()
const loading = ref(false)
const error = ref('')
const form = reactive({ username: '', password: '' })
const rules = {
  username: [{ required: true, message: '请输入平台管理员账号', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }]
}

async function submit() {
  await formRef.value.validate()
  error.value = ''
  loading.value = true
  try {
    const session = await platformLogin(form.username.trim(), form.password)
    platform.setSession(session)
    router.replace({ name: 'platform-dashboard' })
  } catch (err) {
    error.value = err.message || '登录失败，请检查账号密码'
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.platform-login-wrap {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, #0f172a 0%, #134e4a 100%);
  padding: 20px;
}
.platform-login-card {
  width: 400px;
  background: #fff;
  border-radius: 14px;
  box-shadow: 0 20px 60px rgba(15, 23, 42, 0.35);
  padding: 36px 32px 24px;
}
.login-brand {
  text-align: center;
  margin-bottom: 24px;
}
.login-brand h1 {
  font-size: 20px;
  margin: 12px 0 4px;
  color: #0f172a;
}
.login-brand p {
  font-size: 12px;
  color: #64748b;
  margin: 0;
}
.login-submit {
  width: 100%;
  margin-top: 4px;
}
.login-footer {
  margin-top: 18px;
  font-size: 12px;
  color: #94a3b8;
  text-align: center;
}
</style>

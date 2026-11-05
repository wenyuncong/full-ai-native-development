<template>
  <div>
    <div class="page-head">
      <div>
        <h2>租户管理</h2>
        <p>当前会话状态与租户详情</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- SaaS 运行状态 -->
    <section class="section-card">
      <div class="card-head">
        <h3>SaaS 运行状态</h3>
        <span class="card-sub">GET /v1/saas/status</span>
      </div>
      <AsyncPanel :state="statusState" :error-text="statusErrorText" @retry="loadStatus">
        <div class="desc-list" v-if="saasStatus">
          <div class="desc-item">
            <span class="label">会话模式</span>
            <span class="value">
              <StatusTag :value="saasStatus.mode === 'saas' ? 'ok' : 'info'" :label="saasStatus.mode || '-'" />
            </span>
          </div>
          <div class="desc-item"><span class="label">会话状态</span><span class="value">{{ sessionLabel }}</span></div>
          <div class="desc-item"><span class="label">角色</span><span class="value">{{ roleLabel(saasStatus.role) }}</span></div>
          <div class="desc-item"><span class="label">租户 ID</span><span class="value mono" style="font-size: 12px">{{ saasStatus.tenantId || '-' }}</span></div>
          <div class="desc-item"><span class="label">租户名称</span><span class="value">{{ saasStatus.tenantName || '-' }}</span></div>
          <div class="desc-item"><span class="label">用户名</span><span class="value">{{ saasStatus.username || '-' }}</span></div>
        </div>
      </AsyncPanel>
    </section>

    <!-- 租户详情 -->
    <section class="section-card">
      <div class="card-head">
        <h3>当前租户详情</h3>
        <span class="card-sub">GET /v1/saas/tenant</span>
      </div>
      <AsyncPanel :state="tenantState" :error-text="tenantErrorText" @retry="loadTenant">
        <div class="desc-list" v-if="tenant">
          <div class="desc-item"><span class="label">租户 ID</span><span class="value mono" style="font-size: 12px">{{ tenant.id }}</span></div>
          <div class="desc-item"><span class="label">租户名称</span><span class="value">{{ tenant.name }}</span></div>
          <div class="desc-item">
            <span class="label">套餐</span>
            <span class="value"><StatusTag :value="tenant.plan" :label="planLabel(tenant.plan)" /></span>
          </div>
          <div class="desc-item">
            <span class="label">状态</span>
            <span class="value"><StatusTag :value="tenant.status" /></span>
          </div>
          <div class="desc-item"><span class="label">创建时间</span><span class="value">{{ formatTime(tenant.createdAt) }}</span></div>
          <div class="desc-item"><span class="label">更新时间</span><span class="value">{{ formatTime(tenant.updatedAt) }}</span></div>
        </div>
      </AsyncPanel>
    </section>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useAsyncState } from '../composables/useAsyncState'
import AsyncPanel from '../components/AsyncPanel.vue'
import StatusTag from '../components/StatusTag.vue'
import { formatTime, planLabel, roleLabel } from '../utils/format'
import { saasStatus as fetchSaasStatus, saasTenant } from '../api'

const refreshing = ref(false)
const {
  state: statusState, data: saasStatus, error: statusError, retry: retryStatus, load: loadStatus
} = useAsyncState(fetchSaasStatus, { immediate: true })
const {
  state: tenantState, data: tenant, error: tenantError, retry: retryTenant, load: loadTenant
} = useAsyncState(saasTenant, { immediate: true })

const statusErrorText = computed(() => statusError.value?.message || '状态加载失败')
const tenantErrorText = computed(() => tenantError.value?.message || '租户加载失败')

const sessionLabel = computed(() => {
  const s = saasStatus.value
  if (!s) return '-'
  if (s.active !== undefined) return s.active ? '活跃会话' : '会话已失效'
  if (s.authenticated !== undefined) return s.authenticated ? '已认证' : '未认证'
  return s.session ? '活跃' : '未认证'
})

function refresh() {
  refreshing.value = true
  Promise.all([loadStatus(), loadTenant()]).finally(() => { refreshing.value = false })
}
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h2>用量与配额</h2>
        <p>资源配额对照、用量统计与配额设置</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- 配额对照图表 -->
    <section class="section-card">
      <div class="card-head">
        <h3>用量与配额对照</h3>
        <span class="card-sub">GET /v1/saas/usage · 用量 / 配额</span>
      </div>
      <AsyncPanel :state="usageState" :error-text="usageErrorText" @retry="loadUsage">
        <EChart v-if="usageChartOption" :option="usageChartOption" small style="height: 260px" />
        <div v-else class="state-box"><span>暂无用量数据</span></div>
      </AsyncPanel>
    </section>

    <!-- 用量明细 -->
    <section class="section-card">
      <div class="card-head">
        <h3>用量明细</h3>
        <span class="card-sub">{{ usageRows.length }} 项资源</span>
      </div>
      <AsyncPanel :state="usageState" :error-text="usageErrorText" @retry="loadUsage">
        <el-table v-if="usageRows.length" :data="usageRows" stripe>
          <el-table-column label="资源" min-width="160">
            <template #default="{ row }"><strong>{{ row.resource }}</strong></template>
          </el-table-column>
          <el-table-column label="已用" width="110" align="center">
            <template #default="{ row }">{{ row.amount ?? row.current ?? '-' }}</template>
          </el-table-column>
          <el-table-column label="配额限制" width="120" align="center">
            <template #default="{ row }">{{ row.limit === 0 ? '无限' : (row.limit ?? '-') }}</template>
          </el-table-column>
          <el-table-column label="周期" width="140">
            <template #default="{ row }">{{ row.period || '-' }}</template>
          </el-table-column>
          <el-table-column label="周期区间" min-width="200">
            <template #default="{ row }">
              <span class="mono" style="font-size: 12px">{{ formatTime(row.periodStart) }} ~ {{ formatTime(row.periodEnd) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="占用" width="160">
            <template #default="{ row }">
              <el-progress
                :percentage="pct(row)"
                :status="pct(row) === null ? undefined : pct(row) >= 90 ? 'exception' : pct(row) >= 70 ? 'warning' : 'success'"
                :stroke-width="10"
              />
            </template>
          </el-table-column>
          <el-table-column label="状态" width="110" align="center">
            <template #default="{ row }">
              <StatusTag
                :value="pct(row) === null ? 'info' : pct(row) >= 90 ? 'error' : pct(row) >= 70 ? 'warn' : 'ok'"
                :label="pct(row) === null ? '无限' : pct(row) >= 90 ? '即将超限' : pct(row) >= 70 ? '偏高' : '正常'" />
            </template>
          </el-table-column>
        </el-table>
      </AsyncPanel>
    </section>

    <!-- 配额设置（仅管理员） -->
    <section class="section-card" v-if="auth.isAdmin">
      <div class="card-head">
        <h3>配额设置</h3>
        <span class="card-sub">PUT /v1/saas/quotas</span>
      </div>
      <el-form :model="quotaForm" label-position="top" style="display: grid; grid-template-columns: 1fr 1fr 1fr auto; gap: 0 14px">
        <el-form-item label="资源">
          <el-select v-model="quotaForm.resource" filterable allow-create default-first-option style="width: 100%">
            <el-option v-for="r in resourceOptions" :key="r" :label="r" :value="r" />
          </el-select>
        </el-form-item>
        <el-form-item label="配额上限（0 为无限）">
          <el-input-number v-model="quotaForm.limit" :min="0" style="width: 100%" />
        </el-form-item>
        <el-form-item label="周期">
          <el-select v-model="quotaForm.period" style="width: 100%">
            <el-option label="按月" value="monthly" />
            <el-option label="按日" value="daily" />
            <el-option label="永久" value="total" />
          </el-select>
        </el-form-item>
        <el-form-item label=" ">
          <el-button type="primary" :loading="settingQuota" @click="setQuota">保存配额</el-button>
        </el-form-item>
      </el-form>

      <div class="card-head" style="margin-top: 8px">
        <h3>当前配额</h3>
        <span class="card-sub">GET /v1/saas/quotas</span>
      </div>
      <AsyncPanel :state="quotaState" empty-text="暂无配额设置" :error-text="quotaErrorText" @retry="loadQuotas">
        <el-table v-if="quotaRows.length" :data="quotaRows" stripe>
          <el-table-column label="资源" min-width="160">
            <template #default="{ row }"><strong>{{ row.resource }}</strong></template>
          </el-table-column>
          <el-table-column label="配额上限" width="140" align="center">
            <template #default="{ row }">{{ row.quotaLimit === 0 ? '无限' : row.quotaLimit }}</template>
          </el-table-column>
          <el-table-column label="周期" width="140">
            <template #default="{ row }">{{ row.period || '-' }}</template>
          </el-table-column>
          <el-table-column label="创建时间" width="168">
            <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
          </el-table-column>
        </el-table>
      </AsyncPanel>
    </section>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '../stores/auth'
import { useAsyncState } from '../composables/useAsyncState'
import AsyncPanel from '../components/AsyncPanel.vue'
import StatusTag from '../components/StatusTag.vue'
import EChart from '../components/EChart.vue'
import { formatTime } from '../utils/format'
import { saasUsage, saasQuotas, saasSetQuota } from '../api'

const auth = useAuthStore()
const refreshing = ref(false)

// 用量
const {
  state: usageState, data: usageData, error: usageError, retry: retryUsage, load: loadUsage
} = useAsyncState(async () => {
  const raw = await saasUsage()
  return raw?.items || []
}, { immediate: true })

const usageErrorText = computed(() => usageError.value?.message || '用量加载失败')
const usageRows = computed(() => usageData.value || [])

function pct(row) {
  const amount = row.amount ?? row.current ?? 0
  const limit = row.limit ?? row.quotaLimit ?? 0
  if (!limit) return null
  return Math.min(Math.round((Number(amount) / Number(limit)) * 100), 999)
}

const usageChartOption = computed(() => {
  const rows = usageRows.value
  if (!rows.length) return null
  const names = rows.map((r) => r.resource)
  const used = rows.map((r) => r.amount ?? r.current ?? 0)
  const limits = rows.map((r) => (r.limit === 0 ? null : r.limit))
  const series = [
    {
      name: '已用',
      type: 'bar',
      barWidth: 22,
      itemStyle: { color: '#0d9488', borderRadius: [4, 4, 0, 0] },
      data: used
    }
  ]
  if (limits.some((v) => v !== null)) {
    series.push({
      name: '配额',
      type: 'bar',
      barWidth: 22,
      itemStyle: { color: '#94a3b8', borderRadius: [4, 4, 0, 0] },
      data: limits.map((v) => v ?? 0)
    })
  }
  return {
    tooltip: { trigger: 'axis' },
    legend: { bottom: 0, textStyle: { color: '#64748b', fontSize: 12 } },
    grid: { left: 44, right: 16, top: 20, bottom: 34 },
    xAxis: { type: 'category', data: names, axisLabel: { color: '#64748b' }, axisLine: { lineStyle: { color: '#cbd5e1' } } },
    yAxis: { type: 'value', axisLabel: { color: '#64748b' }, splitLine: { lineStyle: { color: '#e2e8f0' } } },
    series
  }
})

// 配额
const {
  state: quotaState, data: quotaData, error: quotaError, retry: retryQuota, load: loadQuotas
} = useAsyncState(async () => {
  const raw = await saasQuotas()
  return raw?.items || []
}, { immediate: true })

const quotaErrorText = computed(() => quotaError.value?.message || '配额加载失败')
const quotaRows = computed(() => quotaData.value || [])

const resourceOptions = ['missions', 'api_calls', 'users', 'storage', 'audit_entries']
const quotaForm = ref({ resource: 'missions', limit: 100, period: 'monthly' })
const settingQuota = ref(false)

async function setQuota() {
  if (!quotaForm.value.resource) {
    ElMessage.warning('请选择或输入资源名')
    return
  }
  settingQuota.value = true
  try {
    await saasSetQuota({
      resource: quotaForm.value.resource,
      limit: quotaForm.value.limit,
      period: quotaForm.value.period
    })
    ElMessage.success('配额已更新')
    loadQuotas()
    loadUsage()
  } catch (err) {
    ElMessage.error(`设置失败：${err.message}`)
  } finally {
    settingQuota.value = false
  }
}

function refresh() {
  refreshing.value = true
  Promise.all([loadUsage(), loadQuotas()]).finally(() => { refreshing.value = false })
}
</script>

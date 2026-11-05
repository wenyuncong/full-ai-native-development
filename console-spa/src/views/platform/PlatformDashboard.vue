<template>
  <div>
    <AsyncPanel :state="state" :errorText="error?.message" @retry="retry">
      <template #default>
        <!-- 工具栏 -->
        <div class="toolbar">
          <div class="toolbar-left">
            <h2 style="margin: 0; font-size: 16px">运营看板</h2>
            <span class="card-sub">平台全局指标与收入概览</span>
          </div>
          <el-button @click="retry">
            <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
          </el-button>
        </div>

        <!-- KPI 卡 -->
        <div class="kpi-grid">
          <KpiCard
            v-for="k in kpis"
            :key="k.label"
            :label="k.label"
            :value="k.value"
            :hint="k.hint"
            :icon="k.icon"
          />
        </div>

        <!-- 图表区 -->
        <div class="chart-grid">
          <section class="section-card">
            <div class="card-head">
              <h3>租户套餐分布</h3>
              <span class="card-sub">各套餐租户数量占比</span>
            </div>
            <EChart v-if="planChartOption" :option="planChartOption" />
            <div v-else class="state-box"><span>暂无套餐分布数据</span></div>
          </section>

          <section class="section-card">
            <div class="card-head">
              <h3>租户生命周期状态</h3>
              <span class="card-sub">active / suspended / banned</span>
            </div>
            <EChart v-if="statusChartOption" :option="statusChartOption" />
            <div v-else class="state-box"><span>暂无状态分布数据</span></div>
          </section>
        </div>
      </template>
    </AsyncPanel>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useAsyncState } from '../../composables/useAsyncState'
import AsyncPanel from '../../components/AsyncPanel.vue'
import KpiCard from '../../components/KpiCard.vue'
import EChart from '../../components/EChart.vue'
import { platformMetrics } from '../../api/platform'

const { state, data, error, retry } = useAsyncState(platformMetrics, { immediate: true })

function num(v) {
  if (v === null || v === undefined || Number.isNaN(Number(v))) return 0
  return Number(v)
}

const kpis = computed(() => {
  const m = data.value || {}
  const byStatus = m.tenantByStatus || {}
  const byPlan = m.tenantByPlan || {}
  return [
    { label: `租户总数（活跃 ${num(byStatus.active)}）`, value: num(m.tenantTotal), icon: 'OfficeBuilding' },
    { label: '用户总数', value: num(m.userTotal), icon: 'UserFilled' },
    { label: '月度经常性收入 MRR', value: formatMoney(m.mrrCents), icon: 'TrendCharts' },
    { label: '已确认收入（已扣退款）', value: formatMoney(m.recognizedRevenueCents ?? m.paidTotalCents), icon: 'Money' },
    { label: '待确认收入', value: formatMoney(m.pendingRevenueCents), icon: 'Clock' },
    { label: '已退款金额', value: formatMoney(m.refundedCents), icon: 'RefreshLeft' }
  ]
})

function formatMoney(fen) {
  const n = Number(fen)
  if (!Number.isFinite(n) || n === 0) return '¥0'
  return `¥${(n / 100).toLocaleString('zh-CN', { maximumFractionDigits: 2 })}`
}

function rate(v) {
  const n = Number(v)
  if (!Number.isFinite(n)) return '-'
  return `${(n * 100).toFixed(1)}%`
}

const planChartOption = computed(() => {
  const m = data.value || {}
  const dist = m.tenantByPlan || m.planDist || {}
  const entries = Object.entries(dist)
  if (!entries.length) return null
  return {
    tooltip: { trigger: 'item', formatter: '{b}: {c}（{d}%）' },
    legend: { bottom: 0, textStyle: { color: '#475569' } },
    series: [{
      type: 'pie',
      radius: ['40%', '68%'],
      center: ['50%', '44%'],
      itemStyle: { borderRadius: 6, borderColor: '#fff', borderWidth: 2 },
      label: { color: '#475569' },
      data: entries.map(([name, value]) => ({ name, value: num(value) }))
    }],
    color: ['#0d9488', '#0ea5e9', '#f59e0b', '#94a3b8']
  }
})

const statusChartOption = computed(() => {
  const m = data.value || {}
  const byStatus = m.tenantByStatus || {}
  const active = num(byStatus.active)
  const suspended = num(byStatus.suspended)
  const banned = num(byStatus.banned)
  if (active + suspended + banned === 0) return null
  return {
    tooltip: { trigger: 'axis' },
    grid: { left: 40, right: 16, top: 24, bottom: 28 },
    xAxis: { type: 'category', data: ['活跃', '停用', '封禁'], axisLabel: { color: '#475569' } },
    yAxis: { type: 'value', axisLabel: { color: '#94a3b8' } },
    series: [{
      type: 'bar',
      barWidth: 38,
      itemStyle: { borderRadius: [6, 6, 0, 0], color: '#0d9488' },
      data: [
        { value: active, itemStyle: { color: '#0d9488' } },
        { value: suspended, itemStyle: { color: '#f59e0b' } },
        { value: banned, itemStyle: { color: '#ef4444' } }
      ]
    }]
  }
})
</script>

<style scoped>
.kpi-grid {
  display: grid;
  grid-template-columns: repeat(6, 1fr);
  gap: 14px;
  margin: 16px 0;
}
@media (max-width: 1200px) {
  .kpi-grid { grid-template-columns: repeat(3, 1fr); }
}
.chart-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
}
@media (max-width: 1100px) {
  .chart-grid { grid-template-columns: 1fr; }
}
</style>

<template>
  <div>
    <div class="page-head">
      <div>
        <h2>总览仪表盘</h2>
        <p>项目唯一真相、能力面与治理状态一览</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <AsyncPanel :state="state" :error-text="errorText" @retry="refresh">
      <!-- KPI 卡 -->
      <div class="kpi-grid">
        <KpiCard label="项目目标" :value="project?.goals?.length ?? '-'" icon="Flag" tone="teal" />
        <KpiCard label="唯一真相" :value="project?.truths?.length ?? '-'" icon="Collection" tone="slate" />
        <KpiCard label="原子能力" :value="capabilityCount" icon="Cpu" tone="cyan" />
        <KpiCard label="当前任务" :value="project?.tasks?.length ?? '-'" icon="Tickets" tone="amber" />
        <KpiCard label="交付证据" :value="project?.evidence?.length ?? '-'" icon="DocumentChecked" tone="green" />
        <KpiCard
          label="审计链记录"
          :value="chain?.records ?? '-'"
          icon="Notebook"
          tone="slate"
          :value-color="chain && chain.valid === false ? 'var(--danger)' : ''"
        />
      </div>

      <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 18px">
        <!-- 项目摘要 -->
        <section class="section-card" style="grid-column: 1 / -1">
          <div class="card-head">
            <h3>{{ project?.name || '项目地图' }}</h3>
            <span class="card-sub">Project Map v{{ project?.version || '-' }}</span>
          </div>
          <p style="margin: 0 0 12px; color: var(--slate-600)">{{ project?.summary || '暂无项目摘要' }}</p>
          <div v-if="git" class="desc-list">
            <div class="desc-item">
              <span class="label">Git 状态</span>
              <span class="value">
                <StatusTag :value="git.available ? (git.dirty ? 'dirty' : 'ok') : 'error'"
                  :label="git.available ? (git.dirty ? `有变更 · ${git.changes?.length || 0} 处` : '工作区干净') : '不可用'" />
              </span>
            </div>
            <div class="desc-item"><span class="label">分支</span><span class="value mono">{{ git.branch || '-' }}</span></div>
            <div class="desc-item"><span class="label">提交</span><span class="value mono">{{ git.commit || '-' }}</span></div>
            <div class="desc-item"><span class="label">契约版本</span><span class="value mono">{{ governance?.contractVersion || '-' }}</span></div>
            <div class="desc-item"><span class="label">治理模式</span><span class="value">{{ auth.isSaaS ? 'SaaS 多租户' : '本地软鉴权' }}</span></div>
          </div>
        </section>

        <!-- 能力面风险分布 -->
        <section class="section-card">
          <div class="card-head">
            <h3>能力面风险分布</h3>
            <span class="card-sub">{{ capabilityCount }} 个已注册能力面</span>
          </div>
          <EChart v-if="riskChartOption" :option="riskChartOption" small />
          <div v-else class="state-box"><span>暂无能力面数据</span></div>
        </section>

        <!-- 任务状态分布 -->
        <section class="section-card">
          <div class="card-head">
            <h3>任务状态分布</h3>
            <span class="card-sub">按项目地图任务状态统计</span>
          </div>
          <EChart v-if="taskChartOption" :option="taskChartOption" small />
          <div v-else class="state-box"><span>暂无任务数据</span></div>
        </section>

        <!-- 审计链校验汇总 -->
        <section class="section-card" style="grid-column: 1 / -1">
          <div class="card-head">
            <h3>审计链校验汇总</h3>
            <span class="card-sub">GET /v1/audit/chain</span>
          </div>
          <div v-if="chain" class="desc-list">
            <div class="desc-item">
              <span class="label">链完整性</span>
              <span class="value">
                <StatusTag :value="chain.valid ? 'ok' : 'error'" :label="chain.valid ? '链完整' : '链异常'" />
              </span>
            </div>
            <div class="desc-item"><span class="label">记录数</span><span class="value">{{ chain.records ?? '-' }}</span></div>
            <div class="desc-item"><span class="label">遗留记录</span><span class="value">{{ chain.legacyRecords ?? 0 }}</span></div>
            <div class="desc-item"><span class="label">最新哈希</span><span class="value mono" style="font-size: 12px">{{ chain.latestHash || '-' }}</span></div>
            <div v-if="chain.failure" class="desc-item"><span class="label">异常原因</span><span class="value" style="color: var(--danger)">{{ chain.failure }}</span></div>
          </div>
          <div v-else class="state-box"><span>审计链无数据</span></div>
        </section>
      </div>
    </AsyncPanel>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useAuthStore } from '../stores/auth'
import { useAsyncState } from '../composables/useAsyncState'
import AsyncPanel from '../components/AsyncPanel.vue'
import KpiCard from '../components/KpiCard.vue'
import StatusTag from '../components/StatusTag.vue'
import EChart from '../components/EChart.vue'
import { projectMap, capabilities, governanceStatus, auditChain } from '../api'

const auth = useAuthStore()
const refreshing = ref(false)

async function loadAll() {
  const [pm, caps, gov, chain] = await Promise.all([
    projectMap().catch(() => null),
    capabilities().catch(() => null),
    governanceStatus().catch(() => null),
    auditChain().catch(() => null)
  ])
  return { pm, caps, gov, chain }
}

const { state, data, error, retry, load } = useAsyncState(loadAll, { immediate: true })

const errorText = computed(() => error.value?.message || '加载失败')
const project = computed(() => data.value?.pm?.project || null)
const git = computed(() => data.value?.pm?.git || null)
const governance = computed(() => data.value?.gov || null)
const chain = computed(() => data.value?.chain || data.value?.gov?.auditChain || null)

const capabilityCount = computed(() => {
  const pmCaps = project.value?.capabilities?.length ?? 0
  const capsItems = data.value?.caps?.items?.length ?? 0
  return pmCaps || capsItems
})

function refresh() {
  refreshing.value = true
  load().finally(() => { refreshing.value = false })
}

const riskChartOption = computed(() => {
  const caps = project.value?.capabilities || data.value?.caps?.items || []
  if (!caps.length) return null
  const counts = {}
  caps.forEach((c) => {
    const risk = c.risk || c.riskLevel || 'L0'
    counts[risk] = (counts[risk] || 0) + 1
  })
  const keys = Object.keys(counts).sort()
  return {
    tooltip: { trigger: 'axis' },
    grid: { left: 40, right: 16, top: 20, bottom: 28 },
    xAxis: { type: 'category', data: keys, axisLabel: { color: '#64748b' }, axisLine: { lineStyle: { color: '#cbd5e1' } } },
    yAxis: { type: 'value', minInterval: 1, axisLabel: { color: '#64748b' }, splitLine: { lineStyle: { color: '#e2e8f0' } } },
    series: [{
      type: 'bar',
      data: keys.map((k) => counts[k]),
      barWidth: 36,
      itemStyle: { color: '#0d9488', borderRadius: [6, 6, 0, 0] }
    }]
  }
})

const taskChartOption = computed(() => {
  const tasks = project.value?.tasks || []
  if (!tasks.length) return null
  const counts = {}
  tasks.forEach((t) => {
    const s = t.status || 'unknown'
    counts[s] = (counts[s] || 0) + 1
  })
  const keys = Object.keys(counts)
  const palette = { active: '#16a34a', done: '#0d9488', completed: '#0d9488', pending: '#d97706', blocked: '#dc2626', failed: '#dc2626', unknown: '#94a3b8' }
  return {
    tooltip: { trigger: 'item' },
    legend: { bottom: 0, textStyle: { color: '#64748b', fontSize: 12 } },
    series: [{
      type: 'pie',
      radius: ['45%', '72%'],
      center: ['50%', '44%'],
      itemStyle: { borderRadius: 6, borderColor: '#fff', borderWidth: 2 },
      label: { color: '#475569', fontSize: 12 },
      data: keys.map((k) => ({
        name: k,
        value: counts[k],
        itemStyle: { color: palette[k] || '#0ea5e9' }
      }))
    }]
  }
})
</script>

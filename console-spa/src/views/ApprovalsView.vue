<template>
  <div>
    <div class="page-head">
      <div>
        <h2>审批管理</h2>
        <p>按 Mission 查看审查记录与状态汇总（决策提交不在冻结契约范围内，只读展示）</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <section class="section-card compact">
      <div class="filter-bar">
        <span style="font-size: 13px; color: var(--slate-500)">选择 Mission</span>
        <el-select v-model="selectedMission" placeholder="请先加载 Mission" clearable style="width: 280px" @change="handleMissionChange">
          <el-option v-for="m in missionOptions" :key="m.missionId" :label="m.title || m.missionId" :value="m.missionId" />
        </el-select>
        <el-button size="small" @click="loadMissions">加载 Mission</el-button>
      </div>
    </section>

    <section class="section-card compact">
      <div class="kpi-grid" style="margin-bottom: 0">
        <KpiCard label="待审批" :value="summary.pending" icon="Clock" tone="amber" />
        <KpiCard label="已批准" :value="summary.approved" icon="CircleCheck" tone="green" />
        <KpiCard label="已拒绝" :value="summary.rejected" icon="CircleClose" tone="slate" />
        <KpiCard label="总计" :value="summary.total" icon="List" tone="teal" />
      </div>
    </section>

    <section class="section-card">
      <div class="card-head">
        <h3>审查记录</h3>
        <span class="card-sub">{{ selectedMission ? `Mission ${selectedMission}` : '未选择' }}</span>
      </div>
      <AsyncPanel :state="state" empty-text="尚无审查记录" :error-text="errorText" @retry="loadRecords">
        <el-table v-if="records.length" :data="records" stripe>
          <el-table-column label="记录 ID" min-width="180">
            <template #default="{ row }"><code class="mono">{{ row.recordId || row.id || row.taskRunId || '-' }}</code></template>
          </el-table-column>
          <el-table-column label="类型" width="120">
            <template #default="{ row }">{{ row.kind || row.type || 'review' }}</template>
          </el-table-column>
          <el-table-column label="状态" width="120" align="center">
            <template #default="{ row }"><StatusTag :value="row.status || row.decision" /></template>
          </el-table-column>
          <el-table-column label="决策者" width="140">
            <template #default="{ row }">{{ row.decidedBy || row.reviewer || '-' }}</template>
          </el-table-column>
          <el-table-column label="评论" min-width="200" show-overflow-tooltip>
            <template #default="{ row }">{{ row.comment || row.reason || '-' }}</template>
          </el-table-column>
          <el-table-column label="时间" width="168">
            <template #default="{ row }">{{ formatTime(row.decidedAt || row.createdAt) }}</template>
          </el-table-column>
        </el-table>
      </AsyncPanel>
    </section>
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import { useAsyncState } from '../composables/useAsyncState'
import AsyncPanel from '../components/AsyncPanel.vue'
import KpiCard from '../components/KpiCard.vue'
import StatusTag from '../components/StatusTag.vue'
import { formatTime } from '../utils/format'
import { missions, missionReviewRecords } from '../api'

const refreshing = ref(false)
const missionOptions = ref([])
const selectedMission = ref('')
const summary = reactive({ pending: 0, approved: 0, rejected: 0, total: 0 })

const { state, data, error, load } = useAsyncState(async () => {
  if (!selectedMission.value) return []
  const raw = await missionReviewRecords(selectedMission.value)
  return raw?.items || []
}, { immediate: false })

const records = computed(() => data.value || [])
const errorText = computed(() => error.value?.message || '加载失败')

function computeSummary(items) {
  summary.total = items.length
  summary.pending = 0
  summary.approved = 0
  summary.rejected = 0
  items.forEach((r) => {
    const s = String(r.status || r.decision || '').toLowerCase()
    if (s.includes('pending') || s.includes('awaiting')) summary.pending++
    else if (s.includes('approve') || s.includes('pass') || s.includes('allowed')) summary.approved++
    else if (s.includes('reject') || s.includes('deny') || s.includes('blocked')) summary.rejected++
  })
}

async function loadRecords() {
  const result = await load()
  computeSummary(result || [])
}

function handleMissionChange() {
  loadRecords()
}

async function loadMissions() {
  try {
    const raw = await missions()
    missionOptions.value = raw?.items || []
  } catch {
    missionOptions.value = []
  }
}

function refresh() {
  refreshing.value = true
  Promise.all([loadMissions(), loadRecords()]).finally(() => { refreshing.value = false })
}

loadMissions()
</script>

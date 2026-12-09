<template>
  <div>
    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <h2>审批管理</h2>
        <span class="brand-sub">按 Mission 查看审查记录与状态汇总（决策提交不在冻结契约范围内，只读展示）</span>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- Mission 选择（保留） -->
    <section class="section-card compact">
      <div class="filter-bar" style="margin-bottom: 0">
        <span style="font-size: 13px; color: var(--slate-500)">选择 Mission</span>
        <el-select v-model="selectedMission" placeholder="请先加载 Mission" clearable style="width: 280px" @change="handleMissionChange">
          <el-option v-for="m in missionOptions" :key="m.missionId" :label="m.title || m.missionId" :value="m.missionId" />
        </el-select>
        <el-button size="small" @click="loadMissions">加载 Mission</el-button>
      </div>
    </section>

    <!-- 既有 KPI（保留，基于全量记录） -->
    <section class="section-card compact">
      <div class="kpi-grid" style="margin-bottom: 0">
        <KpiCard label="待审批" :value="summary.pending" icon="Clock" tone="amber" />
        <KpiCard label="已批准" :value="summary.approved" icon="CircleCheck" tone="green" />
        <KpiCard label="已拒绝" :value="summary.rejected" icon="CircleClose" tone="slate" />
        <KpiCard label="总计" :value="summary.total" icon="List" tone="teal" />
      </div>
    </section>

    <!-- 汇总条（随筛选结果变化） -->
    <div class="stat-strip">
      <div class="stat-item"><span class="stat-num">{{ reviewTable.summary.value.total }}</span><span class="stat-label">筛选记录</span></div>
      <div class="stat-item"><span class="stat-num warn">{{ reviewTable.summary.value.pending }}</span><span class="stat-label">待审批</span></div>
      <div class="stat-item"><span class="stat-num ok">{{ reviewTable.summary.value.approved }}</span><span class="stat-label">已批准</span></div>
      <div class="stat-item"><span class="stat-num danger">{{ reviewTable.summary.value.rejected }}</span><span class="stat-label">已拒绝</span></div>
    </div>

    <!-- 表格 -->
    <section class="section-card">
      <div class="card-head">
        <h3>审查记录</h3>
        <span class="card-sub">{{ selectedMission ? `Mission ${selectedMission}` : '未选择' }} · 筛选 {{ reviewTable.total.value }} 条</span>
      </div>

      <!-- 条件栏 -->
      <div class="filter-bar">
        <el-input
          v-model="reviewTable.keyword.value"
          placeholder="搜索 记录 ID / 类型 / 决策者 / 评论"
          clearable
          @keyup.enter="reviewTable.search"
          @clear="reviewTable.search"
        />
        <el-select v-model="reviewTable.selected.kind" placeholder="类型" clearable @change="reviewTable.search">
          <el-option v-for="k in kindOptions" :key="k" :label="k" :value="k" />
        </el-select>
        <el-select v-model="reviewTable.selected.status" placeholder="状态" clearable @change="reviewTable.search">
          <el-option v-for="s in statusOptions" :key="s" :label="s" :value="s" />
        </el-select>
        <el-button type="primary" plain @click="reviewTable.search">查询</el-button>
      </div>

      <AsyncPanel :state="state" empty-text="尚无审查记录" :error-text="errorText" @retry="loadRecords">
        <el-table :data="reviewTable.pagedRows.value" stripe style="width: 100%">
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

        <!-- 分页 -->
        <div class="pager">
          <el-pagination
            :current-page="reviewTable.page.value"
            :page-size="reviewTable.size.value"
            :total="reviewTable.total.value"
            :page-sizes="[10, 20, 50, 100]"
            layout="total, sizes, prev, pager, next, jumper"
            @current-change="reviewTable.handlePageChange"
            @size-change="reviewTable.handleSizeChange"
          />
        </div>
      </AsyncPanel>
    </section>
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import { useAsyncState } from '../composables/useAsyncState'
import { useClientTable } from '../composables/useClientTable'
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

// 归一化：状态/类型可能落在 status|decision、kind|type 两个字段，统一成 _status/_kind 供筛选与汇总
const reviewRows = computed(() => (data.value || []).map((r) => ({
  ...r,
  _status: r.status || r.decision || '',
  _kind: r.kind || r.type || 'review'
})))

function classifyStatus(s) {
  const t = String(s || '').toLowerCase()
  if (t.includes('pending') || t.includes('awaiting')) return 'pending'
  if (t.includes('approve') || t.includes('accept') || t.includes('pass') || t.includes('allowed')) return 'approved'
  if (t.includes('reject') || t.includes('deny') || t.includes('blocked')) return 'rejected'
  return 'other'
}

const reviewTable = useClientTable(reviewRows, {
  pageSize: 20,
  keywordFields: ['recordId', 'id', 'taskRunId', '_kind', '_status', 'decidedBy', 'reviewer', 'comment', 'reason'],
  selectFilters: [
    { key: 'kind', field: '_kind' },
    { key: 'status', field: '_status' }
  ],
  summaryFn: (rows) => ({
    total: rows.length,
    pending: rows.filter((r) => classifyStatus(r._status) === 'pending').length,
    approved: rows.filter((r) => classifyStatus(r._status) === 'approved').length,
    rejected: rows.filter((r) => classifyStatus(r._status) === 'rejected').length
  })
})

const kindOptions = computed(() =>
  [...new Set(reviewTable.allRows.value.map((r) => r._kind).filter(Boolean))].sort())
const statusOptions = computed(() =>
  [...new Set(reviewTable.allRows.value.map((r) => r._status).filter(Boolean))].sort())

function computeSummary(items) {
  summary.total = items.length
  summary.pending = 0
  summary.approved = 0
  summary.rejected = 0
  items.forEach((r) => {
    const s = String(r.status || r.decision || '').toLowerCase()
    if (s.includes('pending') || s.includes('awaiting')) summary.pending++
    else if (s.includes('approve') || s.includes('accept') || s.includes('pass') || s.includes('allowed')) summary.approved++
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

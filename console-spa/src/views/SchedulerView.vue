<template>
  <div>
    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <h2>调度管理</h2>
        <span class="brand-sub">按 Mission 查看 TaskGraph 与 TaskRun</span>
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

    <!-- 调度汇总 KPI（保留，基于全量） -->
    <section class="section-card compact">
      <div class="kpi-grid" style="margin-bottom: 0">
        <KpiCard label="TaskGraph" :value="summary.taskGraphs" icon="Share" tone="teal" />
        <KpiCard label="TaskRun" :value="summary.taskRuns" icon="Timer" tone="cyan" />
        <KpiCard label="待调度" :value="summary.pending" icon="Clock" tone="amber" />
        <KpiCard label="运行中" :value="summary.running" icon="Loading" tone="slate" />
        <KpiCard label="已完成" :value="summary.done" icon="CircleCheck" tone="green" />
      </div>
    </section>

    <!-- TaskGraph 列表 -->
    <section class="section-card">
      <div class="card-head">
        <h3>TaskGraph 列表</h3>
        <span class="card-sub">{{ selectedMission ? `Mission ${selectedMission}` : '未选择' }} · 筛选 {{ graphTable.total.value }} 条</span>
      </div>

      <!-- 条件栏 -->
      <div class="filter-bar">
        <el-input
          v-model="graphTable.keyword.value"
          placeholder="搜索 TaskGraph ID / 状态"
          clearable
          @keyup.enter="graphTable.search"
          @clear="graphTable.search"
        />
        <el-select v-model="graphTable.selected.status" placeholder="状态" clearable @change="graphTable.search">
          <el-option v-for="s in graphStatusOptions" :key="s" :label="s" :value="s" />
        </el-select>
        <el-button type="primary" plain @click="graphTable.search">查询</el-button>
      </div>

      <!-- 汇总条（随筛选结果变化） -->
      <div class="stat-strip">
        <div class="stat-item"><span class="stat-num">{{ graphTable.summary.value.total }}</span><span class="stat-label">图谱总数</span></div>
        <div class="stat-item"><span class="stat-num ok">{{ graphTable.summary.value.done }}</span><span class="stat-label">已完成</span></div>
        <div class="stat-item"><span class="stat-num warn">{{ graphTable.summary.value.active }}</span><span class="stat-label">进行中</span></div>
      </div>

      <AsyncPanel :state="graphState" empty-text="该 Mission 尚无 TaskGraph" :error-text="graphErrorText" @retry="loadGraphs">
        <el-table :data="graphTable.pagedRows.value" stripe style="width: 100%">
          <el-table-column label="TaskGraph ID" min-width="200">
            <template #default="{ row }"><code class="mono">{{ row.taskGraphId || row.id }}</code></template>
          </el-table-column>
          <el-table-column label="任务数" width="120" align="center">
            <template #default="{ row }">{{ row.tasks?.length ?? row.taskCount ?? '-' }}</template>
          </el-table-column>
          <el-table-column label="状态" width="120" align="center">
            <template #default="{ row }"><StatusTag :value="row.status" /></template>
          </el-table-column>
        </el-table>

        <!-- 分页 -->
        <div class="pager">
          <el-pagination
            :current-page="graphTable.page.value"
            :page-size="graphTable.size.value"
            :total="graphTable.total.value"
            :page-sizes="[10, 20, 50, 100]"
            layout="total, sizes, prev, pager, next, jumper"
            @current-change="graphTable.handlePageChange"
            @size-change="graphTable.handleSizeChange"
          />
        </div>
      </AsyncPanel>
    </section>

    <!-- TaskRun 列表 -->
    <section class="section-card">
      <div class="card-head">
        <h3>TaskRun 列表</h3>
        <span class="card-sub">筛选 {{ runTable.total.value }} 条 / 共 {{ runs.length }} 条</span>
      </div>

      <!-- 条件栏 -->
      <div class="filter-bar">
        <el-input
          v-model="runTable.keyword.value"
          placeholder="搜索 TaskRun ID / 任务 / 执行者 / Mission"
          clearable
          @keyup.enter="runTable.search"
          @clear="runTable.search"
        />
        <el-select v-model="runTable.selected.status" placeholder="状态" clearable @change="runTable.search">
          <el-option v-for="s in runStatusOptions" :key="s" :label="s" :value="s" />
        </el-select>
        <el-button type="primary" plain @click="runTable.search">查询</el-button>
      </div>

      <!-- 汇总条（随筛选结果变化） -->
      <div class="stat-strip">
        <div class="stat-item"><span class="stat-num">{{ runTable.summary.value.total }}</span><span class="stat-label">运行总数</span></div>
        <div class="stat-item"><span class="stat-num warn">{{ runTable.summary.value.pending }}</span><span class="stat-label">待调度</span></div>
        <div class="stat-item"><span class="stat-num info">{{ runTable.summary.value.running }}</span><span class="stat-label">运行中</span></div>
        <div class="stat-item"><span class="stat-num ok">{{ runTable.summary.value.done }}</span><span class="stat-label">已完成</span></div>
      </div>

      <AsyncPanel :state="runState" empty-text="尚无 TaskRun" :error-text="runErrorText" @retry="loadRuns">
        <el-table :data="runTable.pagedRows.value" stripe style="width: 100%">
          <el-table-column label="TaskRun ID" min-width="180">
            <template #default="{ row }"><code class="mono">{{ row.taskRunId || row.id }}</code></template>
          </el-table-column>
          <el-table-column label="任务" min-width="160">
            <template #default="{ row }">{{ row.taskId || row.taskRef || '-' }}</template>
          </el-table-column>
          <el-table-column label="状态" width="120" align="center">
            <template #default="{ row }"><StatusTag :value="row.status" /></template>
          </el-table-column>
          <el-table-column label="执行者" width="140">
            <template #default="{ row }">{{ row.executor || row.assignee || '-' }}</template>
          </el-table-column>
          <el-table-column label="创建时间" width="168">
            <template #default="{ row }">{{ formatTime(row.createdAt || row.startedAt) }}</template>
          </el-table-column>
        </el-table>

        <!-- 分页 -->
        <div class="pager">
          <el-pagination
            :current-page="runTable.page.value"
            :page-size="runTable.size.value"
            :total="runTable.total.value"
            :page-sizes="[10, 20, 50, 100]"
            layout="total, sizes, prev, pager, next, jumper"
            @current-change="runTable.handlePageChange"
            @size-change="runTable.handleSizeChange"
          />
        </div>
      </AsyncPanel>
    </section>
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import { useClientTable } from '../composables/useClientTable'
import AsyncPanel from '../components/AsyncPanel.vue'
import KpiCard from '../components/KpiCard.vue'
import StatusTag from '../components/StatusTag.vue'
import { formatTime } from '../utils/format'
import { missions, missionTaskGraphs, missionTaskRuns } from '../api'

const refreshing = ref(false)
const missionOptions = ref([])
const selectedMission = ref('')

const summary = reactive({ taskGraphs: 0, taskRuns: 0, pending: 0, running: 0, done: 0 })

const graphs = ref([])
const runs = ref([])
const graphState = ref('idle')
const runState = ref('idle')
const graphError = ref(null)
const runError = ref(null)
const graphErrorText = computed(() => graphError.value?.message || '加载失败')
const runErrorText = computed(() => runError.value?.message || '加载失败')

async function loadMissions() {
  try {
    const raw = await missions()
    missionOptions.value = raw?.items || []
  } catch {
    missionOptions.value = []
  }
}

async function loadGraphs() {
  if (!selectedMission.value) {
    graphState.value = 'empty'
    return
  }
  graphState.value = 'loading'
  graphError.value = null
  try {
    const raw = await missionTaskGraphs(selectedMission.value)
    graphs.value = raw?.items || []
    summary.taskGraphs = graphs.value.length
    graphState.value = graphs.value.length ? 'success' : 'empty'
  } catch (err) {
    graphError.value = err
    graphState.value = 'error'
  }
}

async function loadRuns() {
  if (!selectedMission.value) {
    runState.value = 'empty'
    return
  }
  runState.value = 'loading'
  runError.value = null
  try {
    const raw = await missionTaskRuns(selectedMission.value)
    runs.value = raw?.items || []
    runState.value = runs.value.length ? 'success' : 'empty'
    computeSummary()
  } catch (err) {
    runError.value = err
    runState.value = 'error'
  }
}

function computeSummary() {
  summary.taskRuns = runs.value.length
  summary.pending = runs.value.filter((r) => /pending|scheduled/.test(String(r.status || '').toLowerCase())).length
  summary.running = runs.value.filter((r) => /running|started|in_progress/.test(String(r.status || '').toLowerCase())).length
  summary.done = runs.value.filter((r) => /done|completed|finished|success|succeeded/.test(String(r.status || '').toLowerCase())).length
}

function handleMissionChange() {
  loadGraphs()
  loadRuns()
}

function refresh() {
  refreshing.value = true
  Promise.all([loadMissions(), selectedMission.value ? loadGraphs() : Promise.resolve(), selectedMission.value ? loadRuns() : Promise.resolve()])
    .finally(() => { refreshing.value = false })
}

// ---- 客户端表格：TaskGraph ----
const graphRows = computed(() => graphs.value || [])
const graphTable = useClientTable(graphRows, {
  pageSize: 20,
  keywordFields: ['taskGraphId', 'id', 'status', 'missionId'],
  selectFilters: [{ key: 'status', field: 'status' }],
  summaryFn: (rows) => ({
    total: rows.length,
    done: rows.filter((r) => /done|complete|success|closed/.test(String(r.status || '').toLowerCase())).length,
    active: rows.filter((r) => /active|running|pending|in_progress/.test(String(r.status || '').toLowerCase())).length
  })
})
const graphStatusOptions = computed(() =>
  [...new Set(graphTable.allRows.value.map((r) => r.status).filter(Boolean))].sort())

// ---- 客户端表格：TaskRun ----
function runBucket(status) {
  const s = String(status || '').toLowerCase()
  if (/pending|scheduled/.test(s)) return 'pending'
  if (/running|started|in_progress/.test(s)) return 'running'
  if (/done|completed|finished|success|succeeded/.test(s)) return 'done'
  return 'other'
}
const runRows = computed(() => runs.value || [])
const runTable = useClientTable(runRows, {
  pageSize: 20,
  keywordFields: ['taskRunId', 'id', 'taskId', 'taskRef', 'executor', 'assignee', 'missionId'],
  selectFilters: [{ key: 'status', field: 'status' }],
  summaryFn: (rows) => ({
    total: rows.length,
    pending: rows.filter((r) => runBucket(r.status) === 'pending').length,
    running: rows.filter((r) => runBucket(r.status) === 'running').length,
    done: rows.filter((r) => runBucket(r.status) === 'done').length
  })
})
const runStatusOptions = computed(() =>
  [...new Set(runTable.allRows.value.map((r) => r.status).filter(Boolean))].sort())

loadMissions()
</script>

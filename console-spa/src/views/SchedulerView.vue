<template>
  <div>
    <div class="page-head">
      <div>
        <h2>调度管理</h2>
        <p>按 Mission 查看 TaskGraph 与 TaskRun</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- Mission 选择 -->
    <section class="section-card compact">
      <div class="filter-bar">
        <span style="font-size: 13px; color: var(--slate-500)">选择 Mission</span>
        <el-select v-model="selectedMission" placeholder="请先加载 Mission" clearable style="width: 280px" @change="handleMissionChange">
          <el-option v-for="m in missionOptions" :key="m.missionId" :label="m.title || m.missionId" :value="m.missionId" />
        </el-select>
        <el-button size="small" @click="loadMissions">加载 Mission</el-button>
      </div>
    </section>

    <!-- 调度汇总 -->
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
        <span class="card-sub">{{ selectedMission ? `Mission ${selectedMission}` : '未选择' }}</span>
      </div>
      <AsyncPanel :state="graphState" empty-text="该 Mission 尚无 TaskGraph" :error-text="graphErrorText" @retry="loadGraphs">
        <el-table v-if="graphs.length" :data="graphs" stripe>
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
      </AsyncPanel>
    </section>

    <!-- TaskRun 列表 -->
    <section class="section-card">
      <div class="card-head">
        <h3>TaskRun 列表</h3>
        <span class="card-sub">{{ runCount }} 条记录</span>
      </div>
      <AsyncPanel :state="runState" empty-text="尚无 TaskRun" :error-text="runErrorText" @retry="loadRuns">
        <el-table v-if="runs.length" :data="runs" stripe>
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
import { missions, missionTaskGraphs, missionTaskRuns } from '../api'

const refreshing = ref(false)
const missionOptions = ref([])
const selectedMission = ref('')

const summary = reactive({ taskGraphs: 0, taskRuns: 0, pending: 0, running: 0, done: 0 })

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
  summary.done = runs.value.filter((r) => /done|completed|finished|success/.test(String(r.status || '').toLowerCase())).length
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

const graphs = ref([])
const runs = ref([])
const graphState = ref('idle')
const runState = ref('idle')
const graphError = ref(null)
const runError = ref(null)
const graphErrorText = computed(() => graphError.value?.message || '加载失败')
const runErrorText = computed(() => runError.value?.message || '加载失败')
const runCount = computed(() => runs.value.length)

loadMissions()
</script>

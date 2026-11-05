<template>
  <div>
    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <h2>任务管理</h2>
        <span class="brand-sub">Mission 列表与事件流（本地模式治理只读）</span>
      </div>
      <div style="display: flex; gap: 10px">
        <el-button :loading="refreshing" @click="refresh">
          <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
        </el-button>
        <el-button v-if="canWrite" type="primary" @click="createVisible = true">
          <el-icon style="margin-right: 6px"><Plus /></el-icon>新建任务
        </el-button>
      </div>
    </div>

    <!-- 汇总统计区 -->
    <div class="stat-strip">
      <div class="stat-item"><span class="stat-num">{{ table.summary.value.total }}</span><span class="stat-label">任务总数</span></div>
      <div class="stat-item"><span class="stat-num info">{{ table.summary.value.projects }}</span><span class="stat-label">涉及项目</span></div>
      <div class="stat-item"><span class="stat-num ok">{{ table.summary.value.done }}</span><span class="stat-label">已完成</span></div>
      <div class="stat-item"><span class="stat-num warn">{{ table.summary.value.active }}</span><span class="stat-label">进行中</span></div>
    </div>

    <!-- 条件栏 -->
    <div class="filter-bar">
      <el-input
        v-model="table.keyword.value"
        placeholder="搜索 Mission ID / 标题 / 项目 / 目标"
        clearable
        @keyup.enter="table.search"
        @clear="table.search"
      />
      <el-select v-model="table.selected.status" placeholder="状态" clearable @change="table.search">
        <el-option v-for="s in statusOptions" :key="s" :label="s" :value="s" />
      </el-select>
      <el-select v-model="table.selected.project" placeholder="项目" clearable @change="table.search">
        <el-option v-for="p in projectOptions" :key="p" :label="p" :value="p" />
      </el-select>
      <el-button type="primary" plain @click="table.search">查询</el-button>
    </div>

    <!-- 数据表格 -->
    <section class="section-card">
      <AsyncPanel :state="state" :error-text="errorText" @retry="refresh">
        <el-table :data="table.pagedRows.value" stripe style="width: 100%">
          <el-table-column label="Mission ID" width="160">
            <template #default="{ row }"><code class="mono">{{ row.missionId }}</code></template>
          </el-table-column>
          <el-table-column label="标题" min-width="180">
            <template #default="{ row }">
              <el-link type="primary" :underline="false" @click="openDetail(row.missionId)">{{ row.title || row.missionId }}</el-link>
            </template>
          </el-table-column>
          <el-table-column label="项目" width="140">
            <template #default="{ row }">{{ row.projectId || '-' }}</template>
          </el-table-column>
          <el-table-column label="目标" min-width="220" show-overflow-tooltip>
            <template #default="{ row }">{{ row.goal || '-' }}</template>
          </el-table-column>
          <el-table-column label="状态" width="110" align="center">
            <template #default="{ row }"><StatusTag :value="row.status" /></template>
          </el-table-column>
          <el-table-column label="创建时间" width="168">
            <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
          </el-table-column>
        </el-table>

        <!-- 分页 -->
        <div class="pager">
          <el-pagination
            :current-page="table.page.value"
            :page-size="table.size.value"
            :total="table.total.value"
            :page-sizes="[10, 20, 50, 100]"
            layout="total, sizes, prev, pager, next, jumper"
            @current-change="table.handlePageChange"
            @size-change="table.handleSizeChange"
          />
        </div>
      </AsyncPanel>
    </section>

    <!-- 新建任务弹窗 -->
    <el-dialog v-model="createVisible" title="新建任务" width="520px" :close-on-click-modal="false">
      <el-form ref="createFormRef" :model="createForm" :rules="createRules" label-position="top">
        <el-form-item label="Mission ID" prop="missionId">
          <el-input v-model="createForm.missionId" placeholder="mission-001" />
        </el-form-item>
        <el-form-item label="项目 ID" prop="projectId">
          <el-input v-model="createForm.projectId" placeholder="default" />
        </el-form-item>
        <el-form-item label="标题" prop="title">
          <el-input v-model="createForm.title" placeholder="任务标题" />
        </el-form-item>
        <el-form-item label="目标" prop="goal">
          <el-input v-model="createForm.goal" type="textarea" :rows="3" placeholder="任务目标描述" />
        </el-form-item>
        <el-form-item label="验收标准（逗号分隔）" prop="acceptance">
          <el-input v-model="createForm.acceptance" placeholder="a1, a2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreate">创建</el-button>
      </template>
    </el-dialog>

    <!-- 任务详情抽屉 -->
    <el-drawer v-model="detailVisible" :title="`任务详情 · ${detailId}`" size="46%">
      <AsyncPanel :state="detailState" :error-text="detailErrorText" @retry="openDetail(detailId)">
        <template v-if="detail">
          <div class="desc-list" style="margin-bottom: 18px">
            <div class="desc-item"><span class="label">标题</span><span class="value">{{ detail.title || '-' }}</span></div>
            <div class="desc-item"><span class="label">项目</span><span class="value">{{ detail.projectId || '-' }}</span></div>
            <div class="desc-item"><span class="label">状态</span><span class="value"><StatusTag :value="detail.status" /></span></div>
            <div class="desc-item"><span class="label">目标</span><span class="value">{{ detail.goal || '-' }}</span></div>
            <div class="desc-item"><span class="label">验收标准</span><span class="value mono" style="font-size: 12px">{{ Array.isArray(detail.acceptance) ? detail.acceptance.join('、') : detail.acceptance || '-' }}</span></div>
          </div>
        </template>
      </AsyncPanel>

      <div class="card-head" style="margin-top: 6px">
        <h3>事件流</h3>
      </div>
      <AsyncPanel :state="eventsState" empty-text="暂无事件" :error-text="eventsErrorText" @retry="openDetail(detailId)">
        <el-timeline v-if="events.length">
          <el-timeline-item
            v-for="(event, index) in events"
            :key="index"
            :timestamp="formatTime(event.occurredAt || event.timestamp)"
            :type="eventColor(event.type || event.eventType)"
          >
            <strong>{{ event.type || event.eventType || 'event' }}</strong>
            <div style="color: var(--slate-500); font-size: 13px; margin-top: 4px">{{ event.message || event.summary || '' }}</div>
          </el-timeline-item>
        </el-timeline>
      </AsyncPanel>
    </el-drawer>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '../stores/auth'
import { useAsyncState } from '../composables/useAsyncState'
import { useClientTable } from '../composables/useClientTable'
import AsyncPanel from '../components/AsyncPanel.vue'
import StatusTag from '../components/StatusTag.vue'
import { formatTime } from '../utils/format'
import { missions, createMission, missionDetail, missionEvents, normalizeList } from '../api'

const auth = useAuthStore()
const canWrite = computed(() => auth.isSaaS && auth.isAdmin)
const refreshing = ref(false)

const { state, data, error, retry, load } = useAsyncState(async () => {
  const raw = await missions()
  return normalizeList(raw)
}, { immediate: true })

const list = computed(() => data.value?.list || [])
const loading = computed(() => state.value === 'loading')
const errorText = computed(() => error.value?.message || '加载失败')

function summarize(rows) {
  const status = (rows || []).map((r) => String(r.status || '').toLowerCase())
  const isDone = (s) => /complete|done|closed|success/.test(s)
  const isActive = (s) => /active|running|in_progress|pending|open/.test(s)
  return {
    total: rows.length,
    projects: new Set((rows || []).map((r) => r.projectId).filter(Boolean)).size,
    done: status.filter(isDone).length,
    active: status.filter(isActive).length
  }
}

const table = useClientTable(list, {
  pageSize: 20,
  keywordFields: ['missionId', 'title', 'projectId', 'goal'],
  selectFilters: [
    { key: 'status', field: 'status' },
    { key: 'project', field: 'projectId' }
  ],
  summaryFn: summarize
})

const statusOptions = computed(() =>
  [...new Set(table.allRows.value.map((r) => r.status).filter(Boolean))].sort())
const projectOptions = computed(() =>
  [...new Set(table.allRows.value.map((r) => r.projectId).filter(Boolean))].sort())

function refresh() {
  refreshing.value = true
  load().finally(() => { refreshing.value = false })
}

// 新建
const createVisible = ref(false)
const createFormRef = ref()
const creating = ref(false)
const createForm = ref({ missionId: '', projectId: 'default', title: '', goal: '', acceptance: '' })
const createRules = {
  missionId: [{ required: true, message: '请输入 Mission ID', trigger: 'blur' }],
  projectId: [{ required: true, message: '请输入项目 ID', trigger: 'blur' }],
  title: [{ required: true, message: '请输入标题', trigger: 'blur' }]
}

async function submitCreate() {
  await createFormRef.value.validate()
  creating.value = true
  try {
    const acceptance = createForm.value.acceptance
      ? createForm.value.acceptance.split(',').map((s) => s.trim()).filter(Boolean)
      : []
    await createMission({
      missionId: createForm.value.missionId.trim(),
      projectId: createForm.value.projectId.trim(),
      title: createForm.value.title.trim(),
      goal: createForm.value.goal.trim(),
      acceptance,
      skillIds: []
    })
    ElMessage.success('任务创建成功')
    createVisible.value = false
    refresh()
  } catch (err) {
    ElMessage.error(`创建失败：${err.message}`)
  } finally {
    creating.value = false
  }
}

// 详情
const detailVisible = ref(false)
const detailId = ref('')
const detail = ref(null)
const events = ref([])
const detailState = ref('idle')
const eventsState = ref('idle')
const detailError = ref(null)
const eventsError = ref(null)

const detailErrorText = computed(() => detailError.value?.message || '加载失败')
const eventsErrorText = computed(() => eventsError.value?.message || '加载失败')

async function openDetail(missionId) {
  detailId.value = missionId
  detailVisible.value = true
  detailState.value = 'loading'
  eventsState.value = 'loading'
  detailError.value = null
  eventsError.value = null
  try {
    detail.value = await missionDetail(missionId)
    detailState.value = 'success'
  } catch (err) {
    detailError.value = err
    detailState.value = 'error'
  }
  try {
    const raw = await missionEvents(missionId)
    events.value = Array.isArray(raw) ? raw : (raw?.items || [])
    eventsState.value = events.value.length ? 'success' : 'empty'
  } catch (err) {
    eventsError.value = err
    eventsState.value = 'error'
  }
}

function eventColor(type) {
  const t = String(type || '').toLowerCase()
  if (t.includes('error') || t.includes('fail') || t.includes('reject')) return 'danger'
  if (t.includes('approve') || t.includes('complete') || t.includes('done')) return 'success'
  if (t.includes('start') || t.includes('run')) return 'primary'
  return 'info'
}
</script>

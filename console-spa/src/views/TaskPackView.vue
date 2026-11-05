<template>
  <div>
    <div class="page-head">
      <div>
        <h2>目标 → 任务包</h2>
        <p>解释层：由业务目标确定性生成九段任务包，支持补全、预览与进入审计链</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- 生成入口 -->
    <section class="section-card">
      <div class="card-head">
        <h3>生成任务包</h3>
        <span class="card-sub">POST /v1/taskpack/generate</span>
      </div>
      <el-form :model="generateForm" label-position="top" @submit.prevent>
        <el-form-item label="业务目标" prop="goal">
          <el-input
            v-model="generateForm.goal"
            type="textarea"
            :rows="3"
            maxlength="500"
            show-word-limit
            placeholder="输入一句业务目标，例如：为开发者提供跨项目的任务执行与证据归档服务"
          />
        </el-form-item>
        <div style="display: flex; align-items: flex-end; gap: 14px; flex-wrap: wrap">
          <el-form-item label="标准模板" style="margin-bottom: 0">
            <el-select v-model="generateForm.templateId" placeholder="选择模板" style="width: 260px">
              <el-option v-for="t in templates" :key="t.id || t.code" :label="t.name || t.id" :value="t.id || t.code" />
            </el-select>
          </el-form-item>
          <el-button v-if="canWrite" type="primary" :loading="generating" @click="generate">
            <el-icon style="margin-right: 6px"><MagicStick /></el-icon>开始生成
          </el-button>
          <el-tag v-if="!canWrite" type="info" effect="plain" size="small">当前角色为只读，不能生成任务包</el-tag>
        </div>
      </el-form>
      <el-alert
        v-if="generateError"
        :title="`生成失败：${generateError}`"
        type="error"
        :closable="false"
        show-icon
        style="margin-top: 12px"
      />
    </section>

    <!-- 汇总统计区 -->
    <div class="stat-strip">
      <div class="stat-item"><span class="stat-num">{{ packStat.total }}</span><span class="stat-label">任务包总数</span></div>
      <div class="stat-item"><span class="stat-num info">{{ packStat.templates }}</span><span class="stat-label">标准模板</span></div>
      <div class="stat-item"><span class="stat-num ok">{{ packStat.deterministic }}</span><span class="stat-label">本页·确定性生成</span></div>
      <div class="stat-item"><span class="stat-num warn">{{ packStat.manual }}</span><span class="stat-label">本页·人工补全</span></div>
      <div class="stat-item"><span class="stat-num info">{{ packStat.llm }}</span><span class="stat-label">本页·AI 预览</span></div>
    </div>

    <!-- 任务包列表 -->
    <section class="section-card">
      <div class="card-head">
        <h3>已生成任务包</h3>
        <span class="card-sub">GET /v1/taskpack · 分页 / 关键词 / 模板筛选</span>
      </div>
      <div class="filter-bar">
        <el-input v-model="filters.keyword" placeholder="搜索目标或 ID" clearable style="width: 220px" @keyup.enter="handleSearch" @clear="handleSearch">
          <template #prefix><el-icon><Search /></el-icon></template>
        </el-input>
        <el-select v-model="filters.templateId" placeholder="模板筛选" clearable style="width: 180px" @change="handleSearch">
          <el-option v-for="t in templates" :key="t.id || t.code" :label="t.name || t.id" :value="t.id || t.code" />
        </el-select>
        <div class="spacer"></div>
        <el-button size="small" type="primary" @click="handleSearch">查询</el-button>
      </div>

      <div v-loading="paged.loading.value">
        <el-table v-if="paged.list.value.length" :data="paged.list.value" stripe>
          <el-table-column label="ID" width="170">
            <template #default="{ row }"><code class="mono">{{ row.id }}</code></template>
          </el-table-column>
          <el-table-column label="目标" min-width="240" show-overflow-tooltip>
            <template #default="{ row }">
              <el-link type="primary" :underline="false" @click="openDetail(row.id)">{{ row.goal || row.id }}</el-link>
            </template>
          </el-table-column>
          <el-table-column label="模板" width="140">
            <template #default="{ row }">{{ templateName(row.templateId) }}</template>
          </el-table-column>
          <el-table-column label="生成方式" width="110" align="center">
            <template #default="{ row }">
              <StatusTag :value="row.provenance?.generatedBy || 'manual'" :label="genByLabel(row.provenance?.generatedBy)" />
            </template>
          </el-table-column>
          <el-table-column label="任务数" width="90" align="center">
            <template #default="{ row }">{{ row.tasks?.length ?? '-' }}</template>
          </el-table-column>
          <el-table-column label="风险" width="100" align="center">
            <template #default="{ row }"><StatusTag :value="maxRisk(row.risks)" :label="maxRiskLabel(row.risks)" /></template>
          </el-table-column>
          <el-table-column label="创建时间" width="168">
            <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
          </el-table-column>
          <el-table-column label="操作" width="150" align="center">
            <template #default="{ row }">
              <el-button size="small" type="primary" link @click="openDetail(row.id)">查看</el-button>
              <el-button v-if="canWrite" size="small" type="success" link :loading="enqueueing === row.id" @click="enqueue(row)">入链</el-button>
            </template>
          </el-table-column>
        </el-table>

        <div v-if="!paged.loading.value && !paged.list.value.length && !paged.error.value" class="state-box">
          <el-icon :size="36" color="#cbd5e1"><Box /></el-icon>
          <span>暂无数据，输入目标生成第一个任务包</span>
        </div>

        <el-alert v-if="paged.error.value" :title="`加载失败：${paged.error.value.message}`" type="error" :closable="false" show-icon>
          <template #default>
            <el-button size="small" type="primary" plain @click="paged.fetchData()" style="margin-top: 6px">
              <el-icon style="margin-right: 6px"><Refresh /></el-icon>重试
            </el-button>
          </template>
        </el-alert>
      </div>

      <div class="pagination-bar">
        <el-pagination
          layout="total, sizes, prev, pager, next, jumper"
          :total="paged.total.value"
          :page-size="paged.size.value"
          :current-page="paged.page.value"
          :page-sizes="[10, 20, 50, 100]"
          @current-change="paged.handlePageChange"
          @size-change="paged.handleSizeChange"
        />
      </div>
    </section>

    <!-- 任务包详情抽屉：九段展示 + 编辑补全 + 预览 + 入链 -->
    <el-drawer v-model="detailVisible" :title="detail ? `任务包 · ${detail.id}` : '任务包详情'" size="62%">
      <AsyncPanel :state="detailState" :error-text="detailErrorText" @retry="openDetail(detailId)">
        <template v-if="detail">
          <div class="card-head" style="margin-bottom: 12px">
            <h3>{{ detail.goal || '未声明目标' }}</h3>
            <div style="display: flex; gap: 8px; align-items: center">
              <StatusTag :value="detail.provenance?.generatedBy || 'manual'" :label="genByLabel(detail.provenance?.generatedBy)" />
              <StatusTag :value="detail.version" :label="detail.version" />
            </div>
          </div>
          <div class="desc-list" style="margin-bottom: 16px">
            <div class="desc-item"><span class="label">任务包 ID</span><span class="value mono" style="font-size: 12px">{{ detail.id }}</span></div>
            <div class="desc-item"><span class="label">模板</span><span class="value">{{ templateName(detail.templateId) }}</span></div>
            <div class="desc-item"><span class="label">创建时间</span><span class="value">{{ formatTime(detail.createdAt) }}</span></div>
            <div class="desc-item"><span class="label">项目</span><span class="value">{{ detail.provenance?.projectId || '-' }}</span></div>
          </div>

          <el-tabs v-model="activeTab">
            <!-- 九段分区展示 -->
            <el-tab-pane label="九段分区" name="sections">
              <div style="display: flex; flex-direction: column; gap: 14px">
                <section class="section-card compact" style="margin-bottom: 0">
                  <div class="card-head"><h3>目标</h3></div>
                  <p style="margin: 0; color: var(--slate-700)">{{ detail.goal || '未声明' }}</p>
                </section>

                <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 14px">
                  <section class="section-card compact" style="margin-bottom: 0">
                    <div class="card-head"><h3>输入</h3><span class="card-sub">{{ countText(detail.inputs) }}</span></div>
                    <div v-if="detail.inputs?.length" style="display: flex; flex-direction: column; gap: 8px">
                      <div v-for="input in detail.inputs" :key="input.name" class="desc-item">
                        <div class="label mono">{{ input.name }} · {{ input.type }}{{ input.required ? '' : '（可选）' }}</div>
                        <div class="value" style="font-weight: 400; font-size: 13px">{{ input.description || '未声明' }}</div>
                      </div>
                    </div>
                    <div v-else class="state-box" style="padding: 14px"><span>未声明</span></div>
                  </section>

                  <section class="section-card compact" style="margin-bottom: 0">
                    <div class="card-head"><h3>输出</h3><span class="card-sub">{{ countText(detail.outputs) }}</span></div>
                    <div v-if="detail.outputs?.length" style="display: flex; flex-direction: column; gap: 8px">
                      <div v-for="output in detail.outputs" :key="output.name" class="desc-item">
                        <div class="label mono">{{ output.name }} · {{ output.type }}</div>
                        <div class="value" style="font-weight: 400; font-size: 13px">{{ output.description || '未声明' }}</div>
                      </div>
                    </div>
                    <div v-else class="state-box" style="padding: 14px"><span>未声明</span></div>
                  </section>
                </div>

                <section class="section-card compact" style="margin-bottom: 0">
                  <div class="card-head"><h3>非目标</h3><span class="card-sub">{{ countText(detail.nonGoals) }}</span></div>
                  <div v-if="detail.nonGoals?.length" style="display: flex; flex-wrap: wrap; gap: 8px">
                    <el-tag v-for="(ng, index) in detail.nonGoals" :key="index" effect="plain" size="default">{{ ng }}</el-tag>
                  </div>
                  <div v-else class="state-box" style="padding: 14px"><span>未声明</span></div>
                </section>

                <section class="section-card compact" style="margin-bottom: 0">
                  <div class="card-head"><h3>验收标准</h3><span class="card-sub">{{ countText(detail.acceptance) }}</span></div>
                  <el-table v-if="detail.acceptance?.length" :data="detail.acceptance" size="small" stripe>
                    <el-table-column label="ID" width="80"><template #default="{ row }"><code class="mono">{{ row.id }}</code></template></el-table-column>
                    <el-table-column label="验收条件" min-width="260"><template #default="{ row }">{{ row.criterion }}</template></el-table-column>
                    <el-table-column label="可验证" width="90" align="center">
                      <template #default="{ row }"><StatusTag :value="row.verifiable ? 'ok' : 'info'" :label="row.verifiable ? '可验证' : '人工'" /></template>
                    </el-table-column>
                  </el-table>
                  <div v-else class="state-box" style="padding: 14px"><span>未声明</span></div>
                </section>

                <section class="section-card compact" style="margin-bottom: 0">
                  <div class="card-head"><h3>场景</h3><span class="card-sub">{{ countText(detail.scenarios) }}</span></div>
                  <el-table v-if="detail.scenarios?.length" :data="detail.scenarios" size="small" stripe>
                    <el-table-column label="ID" width="70"><template #default="{ row }"><code class="mono">{{ row.id }}</code></template></el-table-column>
                    <el-table-column label="场景" min-width="140"><template #default="{ row }"><strong>{{ row.name }}</strong></template></el-table-column>
                    <el-table-column label="前置" min-width="180"><template #default="{ row }">{{ row.given || '未声明' }}</template></el-table-column>
                    <el-table-column label="动作" min-width="180"><template #default="{ row }">{{ row.when || '未声明' }}</template></el-table-column>
                    <el-table-column label="预期" min-width="180"><template #default="{ row }">{{ row.then || '未声明' }}</template></el-table-column>
                  </el-table>
                  <div v-else class="state-box" style="padding: 14px"><span>未声明</span></div>
                </section>

                <section class="section-card compact" style="margin-bottom: 0">
                  <div class="card-head"><h3>边界</h3><span class="card-sub">{{ countText(detail.boundaries) }}</span></div>
                  <el-table v-if="detail.boundaries?.length" :data="detail.boundaries" size="small" stripe>
                    <el-table-column label="类型" width="110">
                      <template #default="{ row }"><StatusTag :value="row.kind" :label="boundaryKindLabel(row.kind)" /></template>
                    </el-table-column>
                    <el-table-column label="边界规则" min-width="320"><template #default="{ row }">{{ row.rule }}</template></el-table-column>
                  </el-table>
                  <div v-else class="state-box" style="padding: 14px"><span>未声明</span></div>
                </section>

                <section class="section-card compact" style="margin-bottom: 0">
                  <div class="card-head"><h3>风险</h3><span class="card-sub">{{ countText(detail.risks) }}</span></div>
                  <el-table v-if="detail.risks?.length" :data="detail.risks" size="small" stripe>
                    <el-table-column label="ID" width="70"><template #default="{ row }"><code class="mono">{{ row.id }}</code></template></el-table-column>
                    <el-table-column label="等级" width="90" align="center">
                      <template #default="{ row }"><StatusTag :value="row.level" :label="riskLevelLabel(row.level)" /></template>
                    </el-table-column>
                    <el-table-column label="风险描述" min-width="240"><template #default="{ row }">{{ row.description }}</template></el-table-column>
                    <el-table-column label="缓解措施" min-width="200"><template #default="{ row }">{{ row.mitigation || '未声明' }}</template></el-table-column>
                  </el-table>
                  <div v-else class="state-box" style="padding: 14px"><span>未声明</span></div>
                </section>

                <section class="section-card compact" style="margin-bottom: 0">
                  <div class="card-head"><h3>任务</h3><span class="card-sub">{{ countText(detail.tasks) }}</span></div>
                  <el-table v-if="detail.tasks?.length" :data="detail.tasks" size="small" stripe>
                    <el-table-column label="ID" width="70"><template #default="{ row }"><code class="mono">{{ row.id }}</code></template></el-table-column>
                    <el-table-column label="标题" min-width="200"><template #default="{ row }">{{ row.title }}</template></el-table-column>
                    <el-table-column label="能力面引用" min-width="140">
                      <template #default="{ row }"><code class="mono">{{ row.capabilityRef || '-' }}</code></template>
                    </el-table-column>
                    <el-table-column label="依赖" min-width="120">
                      <template #default="{ row }"><span class="mono" style="font-size: 12px">{{ (row.dependsOn || []).join('、') || '-' }}</span></template>
                    </el-table-column>
                    <el-table-column label="验收引用" min-width="120">
                      <template #default="{ row }"><span class="mono" style="font-size: 12px">{{ (row.acceptanceRefs || []).join('、') || '-' }}</span></template>
                    </el-table-column>
                  </el-table>
                  <div v-else class="state-box" style="padding: 14px"><span>未声明</span></div>
                </section>
              </div>
            </el-tab-pane>

            <!-- Command Envelope 预览 -->
            <el-tab-pane label="Command Envelope" name="envelope">
              <div class="card-head">
                <h3>Envelope 预览</h3>
                <span class="card-sub">POST /v1/taskpack/complete</span>
              </div>
              <div v-loading="completing">
                <el-alert
                  v-if="completeError"
                  :title="`预览失败：${completeError}`"
                  type="error" :closable="false" show-icon
                  style="margin-bottom: 12px"
                />
                <pre class="result" v-if="envelopeText" style="background: var(--slate-900); color: #cbd5e1; border-radius: 8px; padding: 14px; font-size: 12px; max-height: 460px; overflow: auto; white-space: pre-wrap; word-break: break-all;">{{ envelopeText }}</pre>
                <div v-else-if="!completing && !completeError" class="state-box">
                  <span>点击「预览 Envelope」生成 command envelope 骨架</span>
                </div>
              </div>
              <el-button v-if="canWrite" type="primary" plain style="margin-top: 12px" :loading="completing" @click="previewEnvelope">
                <el-icon style="margin-right: 6px"><View /></el-icon>预览 Envelope
              </el-button>
            </el-tab-pane>
          </el-tabs>

          <!-- 操作条 -->
          <div v-if="canWrite" style="display: flex; gap: 10px; margin-top: 16px; flex-wrap: wrap">
            <el-button type="primary" @click="openEdit">
              <el-icon style="margin-right: 6px"><EditPen /></el-icon>编辑补全
            </el-button>
            <el-button type="success" :loading="enqueueing === detail.id" @click="enqueue(detail)">
              <el-icon style="margin-right: 6px"><Upload /></el-icon>进入审计链
            </el-button>
          </div>
          <div v-if="!canWrite" class="state-box" style="padding: 12px">
            <span style="font-size: 12px; color: var(--slate-400)">当前角色只读：编辑补全、Envelope 预览与入链已隐藏</span>
          </div>
        </template>
      </AsyncPanel>
    </el-drawer>

    <!-- 编辑补全对话框 -->
    <el-dialog v-model="editVisible" title="编辑补全任务包" width="720px" :close-on-click-modal="false" top="4vh">
      <el-alert
        type="info"
        :closable="false"
        show-icon
        style="margin-bottom: 12px"
        title="字段级编辑：目标为文本，其余九段以 JSON 编辑；提交后 generatedBy 将改为 manual"
      />
      <el-form ref="editFormRef" :model="editForm" :rules="editRules" label-position="top">
        <el-form-item label="目标" prop="goal">
          <el-input v-model="editForm.goal" type="textarea" :rows="2" maxlength="500" show-word-limit />
        </el-form-item>
        <el-form-item v-for="key in jsonKeys" :key="key" :label="sectionLabel(key)" :prop="key">
          <el-input
            :model-value="editForm[key]"
            type="textarea"
            :rows="jsonRows(key)"
            class="mono"
            style="font-size: 12px"
            @update:model-value="(val) => onJsonInput(key, val)"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitEdit">保存补全</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '../stores/auth'
import { useAsyncState, usePagedList } from '../composables/useAsyncState'
import AsyncPanel from '../components/AsyncPanel.vue'
import StatusTag from '../components/StatusTag.vue'
import { formatTime } from '../utils/format'
import {
  taskpackGenerate, taskpackList, taskpackDetail, taskpackUpdate,
  taskpackTemplates, taskpackComplete, taskpackEnqueue, normalizeList
} from '../api'

const auth = useAuthStore()
const canWrite = computed(() => auth.isSaaS ? auth.isAdmin : true)

// ---------- 模板 ----------
// 兼容后端模板对象两种形态：{templateId, summary}（taskpack-contract v1 实际返回）与 {id, name, code}（预设计）
const { data: templatesData, retry: retryTemplates } = useAsyncState(async () => {
  const raw = await taskpackTemplates()
  return raw?.items || []
}, { immediate: true })
const templates = computed(() =>
  (templatesData.value || []).map((t) => ({
    ...t,
    id: t.templateId || t.id || t.code,
    name: t.name || t.summary || t.templateId || t.id || t.code
  }))
)

function templateName(id) {
  if (!id) return '-'
  const t = templates.value.find((x) => x.id === id)
  return t ? t.name : id
}

// ---------- 生成 ----------
const generateForm = reactive({ goal: '', templateId: '' })
const generating = ref(false)
const generateError = ref('')

async function generate() {
  if (!generateForm.goal.trim()) {
    generateError.value = '请输入业务目标'
    return
  }
  generateError.value = ''
  generating.value = true
  try {
    const result = await taskpackGenerate({
      goal: generateForm.goal.trim(),
      templateId: generateForm.templateId || undefined,
      inputs: undefined
    })
    ElMessage.success('任务包生成成功')
    const id = result?.id || result?.taskpack?.id
    if (id) {
      openDetail(id)
    }
    paged.fetchData()
  } catch (err) {
    generateError.value = err.message
  } finally {
    generating.value = false
  }
}

// ---------- 列表 ----------
const filters = reactive({ keyword: '', templateId: '' })
const paged = usePagedList(async (params) => {
  const raw = await taskpackList({
    page: params.page, pageSize: params.pageSize,
    keyword: params.keyword, templateId: params.templateId
  })
  return normalizeList(raw)
}, { pageSize: 20 })

function handleSearch() {
  paged.search({ keyword: filters.keyword.trim(), templateId: filters.templateId || '' })
}

// 汇总：总数来自服务端 total，生成方式分布统计当前页（随筛选 / 翻页变化）
const packStat = computed(() => {
  const rows = paged.list.value || []
  const by = (g) => rows.filter((r) => (r.provenance?.generatedBy || 'manual') === g).length
  return {
    total: paged.total.value,
    templates: templates.value.length,
    deterministic: by('deterministic'),
    manual: by('manual'),
    llm: by('llm-preview')
  }
})

const refreshing = ref(false)
function refresh() {
  refreshing.value = true
  Promise.all([paged.fetchData(), retryTemplates()]).finally(() => { refreshing.value = false })
}

// ---------- 详情 ----------
const detailVisible = ref(false)
const detailId = ref('')
const detail = ref(null)
const activeTab = ref('sections')
const detailState = ref('idle')
const detailError = ref(null)
const detailErrorText = computed(() => detailError.value?.message || '加载失败')

async function openDetail(id) {
  detailId.value = id
  detailVisible.value = true
  activeTab.value = 'sections'
  detailState.value = 'loading'
  detailError.value = null
  try {
    detail.value = await taskpackDetail(id)
    detailState.value = 'success'
  } catch (err) {
    detailError.value = err
    detailState.value = 'error'
  }
}

// ---------- Envelope 预览 ----------
const completing = ref(false)
const completeError = ref('')
const envelopeText = ref('')

async function previewEnvelope() {
  if (!detail.value) return
  completing.value = true
  completeError.value = ''
  envelopeText.value = ''
  try {
    const result = await taskpackComplete({ taskPackId: detail.value.id, goal: detail.value.goal, templateId: detail.value.templateId })
    envelopeText.value = JSON.stringify(result, null, 2)
  } catch (err) {
    completeError.value = err.message
  } finally {
    completing.value = false
  }
}

// ---------- 入链 ----------
const enqueueing = ref('')
async function enqueue(row) {
  enqueueing.value = row.id
  try {
    const result = await taskpackEnqueue(row.id)
    ElMessage.success('任务包已进入审计链')
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`入链失败：${err.message}`)
  } finally {
    enqueueing.value = ''
  }
}

// ---------- 编辑补全 ----------
const editVisible = ref(false)
const editFormRef = ref()
const saving = ref(false)
const editForm = ref({})
const jsonKeys = ['inputs', 'outputs', 'nonGoals', 'acceptance', 'scenarios', 'boundaries', 'risks', 'tasks']
const editRules = {
  goal: [{ required: true, message: '目标必填', trigger: 'blur' }, { max: 500, message: '目标不超过 500 字符', trigger: 'blur' }]
}

function sectionLabel(key) {
  return { inputs: '输入', outputs: '输出', nonGoals: '非目标', acceptance: '验收标准', scenarios: '场景', boundaries: '边界', risks: '风险', tasks: '任务' }[key]
}

function jsonRows(key) {
  return { inputs: 4, outputs: 4, nonGoals: 3, acceptance: 4, scenarios: 5, boundaries: 4, risks: 5, tasks: 5 }[key]
}

function openEdit() {
  if (!detail.value) return
  const form = { goal: detail.value.goal || '' }
  jsonKeys.forEach((key) => {
    form[key] = JSON.stringify(detail.value[key] || [], null, 2)
  })
  editForm.value = form
  editVisible.value = true
}

function onJsonInput(key, val) {
  editForm.value[key] = val
}

function parseJsonField(key) {
  const text = String(editForm.value[key] || '').trim()
  if (!text) return []
  const parsed = JSON.parse(text)
  if (!Array.isArray(parsed)) throw new Error(`${sectionLabel(key)}必须是数组`)
  return parsed
}

async function submitEdit() {
  await editFormRef.value.validate()
  // 契约字段级校验：PUT 请求体必须携带 templateId（后端校验 templateId is required）
  const payload = { goal: editForm.value.goal.trim(), templateId: detail.value?.templateId }
  for (const key of jsonKeys) {
    try {
      payload[key] = parseJsonField(key)
    } catch (err) {
      ElMessage.error(`${sectionLabel(key)} JSON 格式错误：${err.message}`)
      return
    }
  }
  saving.value = true
  try {
    await taskpackUpdate(detail.value.id, payload)
    ElMessage.success('任务包已补全保存')
    editVisible.value = false
    openDetail(detail.value.id)
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`保存失败：${err.message}`)
  } finally {
    saving.value = false
  }
}

// ---------- 展示辅助 ----------
function countText(items) {
  return Array.isArray(items) ? `${items.length} 项` : '0 项'
}

function genByLabel(value) {
  return { deterministic: '确定性生成', manual: '人工补全', 'llm-preview': 'AI 预览' }[value] || value || '-'
}

function maxRisk(risks) {
  if (!Array.isArray(risks) || !risks.length) return 'info'
  if (risks.some((r) => r.level === 'high')) return 'high'
  if (risks.some((r) => r.level === 'medium')) return 'medium'
  return 'low'
}

function maxRiskLabel(risks) {
  if (!Array.isArray(risks) || !risks.length) return '未声明'
  return { high: '高风险', medium: '中风险', low: '低风险' }[maxRisk(risks)]
}

function riskLevelLabel(level) {
  return { low: '低风险', medium: '中风险', high: '高风险' }[level] || level || '-'
}

function boundaryKindLabel(kind) {
  return { scope: '范围', risk: '风险', dependency: '依赖', permission: '权限' }[kind] || kind || '-'
}
</script>

<style scoped>
.result {
  font-family: "Cascadia Code", Consolas, monospace;
}
</style>

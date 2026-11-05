<template>
  <div>
    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <h2 style="margin: 0; font-size: 16px">租户治理</h2>
        <span class="card-sub">全平台租户生命周期管理（不经租户 ID 过滤）</span>
      </div>
      <div style="display: flex; gap: 10px">
        <el-button @click="paged.fetchData">
          <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
        </el-button>
        <el-button type="primary" @click="openCreate">
          <el-icon style="margin-right: 6px"><Plus /></el-icon>开通租户
        </el-button>
      </div>
    </div>

    <!-- 汇总统计区 -->
    <div class="stat-strip">
      <div class="stat-item"><span class="stat-num">{{ summary.total }}</span><span class="stat-label">租户总数</span></div>
      <div class="stat-item"><span class="stat-num ok">{{ summary.active }}</span><span class="stat-label">活跃</span></div>
      <div class="stat-item"><span class="stat-num warn">{{ summary.suspended }}</span><span class="stat-label">停用</span></div>
      <div class="stat-item"><span class="stat-num danger">{{ summary.banned }}</span><span class="stat-label">封禁</span></div>
    </div>

    <!-- 条件栏 -->
    <div class="filter-bar">
      <el-input v-model="filter.keyword" placeholder="搜索租户名称 / ID" clearable style="width: 240px" @keyup.enter="doSearch" @clear="doSearch" />
      <el-select v-model="filter.status" placeholder="状态" clearable style="width: 140px" @change="doSearch">
        <el-option label="活跃" value="active" />
        <el-option label="停用" value="suspended" />
        <el-option label="封禁" value="banned" />
      </el-select>
      <el-select v-model="filter.plan" placeholder="套餐" clearable style="width: 140px" @change="doSearch">
        <el-option v-for="p in plans" :key="p.code" :label="p.name" :value="p.code" />
      </el-select>
      <el-button type="primary" plain @click="doSearch">查询</el-button>
    </div>

    <!-- 数据表格 -->
    <AsyncPanel :state="tableState" :errorText="paged.error?.message" @retry="paged.fetchData">
      <template #default>
        <el-table :data="rows" v-loading="loading" stripe>
          <el-table-column label="租户" min-width="200">
            <template #default="{ row }">
              <div style="font-weight: 600; color: #0f172a">{{ row.name || row.tenantName || '-' }}</div>
              <div class="mono" style="font-size: 12px; color: #94a3b8">{{ row.id || row.tenantId }}</div>
            </template>
          </el-table-column>
          <el-table-column label="套餐" width="120">
            <template #default="{ row }">
              <StatusTag :value="row.plan || row.planCode || 'free'" />
            </template>
          </el-table-column>
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <el-tag :type="statusTag(row.status)">{{ statusLabel(row.status) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="用户数" width="90" prop="userCount" />
          <el-table-column label="创建时间" width="170">
            <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
          </el-table-column>
          <el-table-column label="操作" width="380" fixed="right">
            <template #default="{ row }">
              <el-button size="small" link @click="openDetail(row)">详情</el-button>
              <el-button size="small" link type="warning" :disabled="row.status === 'suspended'" @click="doLifecycle(row, 'suspend')">停用</el-button>
              <el-button size="small" link type="success" :disabled="row.status !== 'suspended'" @click="doLifecycle(row, 'resume')">恢复</el-button>
              <el-button size="small" link type="danger" :disabled="row.status === 'banned'" @click="doLifecycle(row, 'ban')">封禁</el-button>
              <el-button size="small" link @click="openPlanDialog(row)">调套餐</el-button>
              <el-button size="small" link @click="openQuotaDialog(row)">调配额</el-button>
            </template>
          </el-table-column>
        </el-table>

        <!-- 分页 -->
        <div class="pager">
          <el-pagination
            :current-page="currentPage"
            :page-size="pageSize"
            :total="totalCount"
            :page-sizes="[10, 20, 50]"
            layout="total, sizes, prev, pager, next, jumper"
            @current-change="paged.handlePageChange"
            @size-change="paged.handleSizeChange"
          />
        </div>
      </template>
    </AsyncPanel>

    <!-- 开通租户对话框 -->
    <el-dialog v-model="createVisible" title="开通租户" width="480px" :close-on-click-modal="false">
      <el-form ref="createFormRef" :model="createForm" :rules="createRules" label-position="top">
        <el-form-item label="租户名称" prop="name">
          <el-input v-model="createForm.name" placeholder="如：演示科技有限公司" maxlength="60" show-word-limit />
        </el-form-item>
        <el-form-item label="管理员账号" prop="adminUsername">
          <el-input v-model="createForm.adminUsername" placeholder="可选，默认 admin" />
        </el-form-item>
        <el-form-item label="管理员初始密码" prop="adminPassword">
          <el-input v-model="createForm.adminPassword" type="password" show-password placeholder="可选，不填则由系统生成" />
        </el-form-item>
        <el-form-item label="初始套餐" prop="plan">
          <el-select v-model="createForm.plan" style="width: 100%">
            <el-option v-for="p in plans" :key="p.code" :label="p.name" :value="p.code" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreate">确认开通</el-button>
      </template>
    </el-dialog>

    <!-- 调套餐对话框 -->
    <el-dialog v-model="planVisible" title="调整租户套餐" width="420px" :close-on-click-modal="false">
      <p style="margin: 0 0 12px; color: #64748b; font-size: 13px">
        目标租户：<b>{{ planTarget?.name }}</b>（当前 {{ planTarget?.plan || 'free' }}）
      </p>
      <el-radio-group v-model="planForm.plan" style="display: flex; flex-direction: column; gap: 10px">
        <el-radio v-for="p in plans" :key="p.code" :value="p.code" :label="p.code">
          {{ p.name }} · ¥{{ p.price / 100 }}/月
        </el-radio>
      </el-radio-group>
      <template #footer>
        <el-button @click="planVisible = false">取消</el-button>
        <el-button type="primary" :loading="planSaving" @click="submitPlan">确认调整</el-button>
      </template>
    </el-dialog>

    <!-- 配额调整对话框 -->
    <el-dialog v-model="quotaVisible" title="调整租户配额" width="480px" :close-on-click-modal="false">
      <p style="margin: 0 0 14px; color: #64748b; font-size: 13px">
        目标租户：<b>{{ quotaTarget?.name }}</b>（{{ quotaTarget?.id }}）
      </p>
      <el-form ref="quotaFormRef" :model="quotaForm" :rules="quotaRules" label-position="top">
        <el-form-item label="配额资源" prop="resource">
          <el-select v-model="quotaForm.resource" placeholder="选择资源或输入自定义标识" filterable allow-create default-first-action style="width: 100%">
            <el-option label="月度任务包数" value="taskpacks_monthly" />
            <el-option label="审计链存储（MB）" value="audit_storage_mb" />
            <el-option label="并发任务数" value="concurrent_tasks" />
            <el-option label="月度 API 调用" value="api_calls_monthly" />
          </el-select>
        </el-form-item>
        <el-form-item label="上限数量（正整数）" prop="limit">
          <el-input-number v-model="quotaForm.limit" :min="1" :max="1000000" :step="1" style="width: 100%" placeholder="如 1000" />
        </el-form-item>
        <el-form-item label="统计周期" prop="period">
          <el-select v-model="quotaForm.period" style="width: 100%">
            <el-option label="按自然月（monthly）" value="monthly" />
            <el-option label="按自然日（daily）" value="daily" />
            <el-option label="一次性（once）" value="once" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="quotaVisible = false">取消</el-button>
        <el-button type="primary" :loading="quotaSaving" @click="submitQuota">确认调整</el-button>
      </template>
    </el-dialog>

    <!-- 租户详情抽屉 -->
    <el-drawer v-model="detailVisible" :title="`租户详情 · ${detail?.name || ''}`" size="560px">
      <div v-loading="detailLoading">
        <template v-if="detail">
          <section class="section-card compact">
            <h4 style="margin: 0 0 10px">基本信息</h4>
            <p class="detail-line">ID：<span class="mono">{{ detail.id }}</span></p>
            <p class="detail-line">状态：<el-tag :type="statusTag(detail.status)">{{ statusLabel(detail.status) }}</el-tag></p>
            <p class="detail-line">套餐：<StatusTag :value="detail.plan || 'free'" /></p>
            <p class="detail-line">创建时间：{{ formatTime(detail.createdAt) }}</p>
          </section>
          <section class="section-card compact">
            <h4 style="margin: 0 0 10px">用户</h4>
            <p class="detail-line">用户数：{{ detail.userCount ?? '-' }}</p>
          </section>
          <section class="section-card compact">
            <h4 style="margin: 0 0 10px">配额</h4>
            <p v-if="detail.quotaList && detail.quotaList.length" v-for="q in detail.quotaList" :key="q.resource" class="detail-line">
              {{ q.resource }}：上限 {{ q.limit }}（{{ q.period }}）
            </p>
            <p v-else class="detail-line">未声明配额</p>
          </section>
        </template>
        <div v-else-if="!detailLoading" class="state-box"><span>未选择租户</span></div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { usePagedList } from '../../composables/useAsyncState'
import AsyncPanel from '../../components/AsyncPanel.vue'
import StatusTag from '../../components/StatusTag.vue'
import { formatTime } from '../../utils/format'
import {
  platformTenants, platformCreateTenant, platformTenantDetail,
  platformSuspendTenant, platformResumeTenant, platformBanTenant,
  platformSetTenantPlan, platformSetTenantQuota, PRESET_PLANS
} from '../../api/platform'
import { normalizePlatformList } from '../../api/platformClient'

const plans = PRESET_PLANS

const filter = reactive({ keyword: '', status: '', plan: '' })

const paged = usePagedList(async ({ page, pageSize, keyword, status, plan }) => {
  const payload = await platformTenants({ page, pageSize, keyword, status, plan })
  return normalizePlatformList(payload)
}, { pageSize: 20 })

// 嵌套 ref 在模板中不会自动 unwrap——显式暴露顶层响应式
const rows = computed(() => paged.list.value)
const totalCount = computed(() => paged.total.value)
const currentPage = computed(() => paged.page.value)
const pageSize = computed(() => paged.size.value)
const loading = computed(() => paged.loading.value)

const tableState = computed(() => {
  if (loading.value && paged.list.value.length === 0) return 'loading'
  if (paged.error.value) return 'error'
  if (!loading.value && paged.list.value.length === 0) return 'empty'
  return 'success'
})

// 汇总统计（当前列表累计）
const summary = computed(() => {
  const list = paged.list.value || []
  return {
    total: paged.total.value,
    active: list.filter((r) => r.status === 'active').length,
    suspended: list.filter((r) => r.status === 'suspended').length,
    banned: list.filter((r) => r.status === 'banned').length
  }
})

function doSearch() {
  paged.search({ keyword: filter.keyword, status: filter.status, plan: filter.plan })
}

function statusLabel(s) {
  return { active: '活跃', suspended: '停用', banned: '封禁' }[s] || s || '未知'
}
function statusTag(s) {
  return { active: 'success', suspended: 'warning', banned: 'danger' }[s] || 'info'
}

// ---------- 开通 ----------
const createVisible = ref(false)
const createFormRef = ref()
const creating = ref(false)
const createForm = reactive({ name: '', adminUsername: '', adminPassword: '', plan: 'free' })
const createRules = {
  name: [{ required: true, message: '请输入租户名称', trigger: 'blur' }]
}

function openCreate() {
  createForm.name = ''
  createForm.adminUsername = ''
  createForm.adminPassword = ''
  createForm.plan = 'free'
  createVisible.value = true
}

async function submitCreate() {
  await createFormRef.value.validate()
  creating.value = true
  try {
    await platformCreateTenant({
      name: createForm.name.trim(),
      adminUsername: createForm.adminUsername.trim() || undefined,
      adminPassword: createForm.adminPassword || undefined,
      plan: createForm.plan
    })
    ElMessage.success('租户开通成功')
    createVisible.value = false
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`开通失败：${err.message}`)
  } finally {
    creating.value = false
  }
}

// ---------- 生命周期操作 ----------
async function doLifecycle(row, action) {
  const label = { suspend: '停用', resume: '恢复', ban: '封禁' }[action]
  try {
    await ElMessageBox.confirm(`确认${label}租户「${row.name || row.id}」？`, `${label}租户`, { type: 'warning' })
  } catch { return }
  try {
    const fn = { suspend: platformSuspendTenant, resume: platformResumeTenant, ban: platformBanTenant }[action]
    await fn(row.id)
    ElMessage.success(`已${label}`)
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`${label}失败：${err.message}`)
  }
}

// ---------- 调套餐 ----------
const planVisible = ref(false)
const planTarget = ref(null)
const planSaving = ref(false)
const planForm = reactive({ plan: 'free' })

function openPlanDialog(row) {
  planTarget.value = row
  planForm.plan = row.plan || 'free'
  planVisible.value = true
}

async function submitPlan() {
  planSaving.value = true
  try {
    await platformSetTenantPlan(planTarget.value.id, planForm.plan)
    ElMessage.success('套餐调整成功')
    planVisible.value = false
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`调整失败：${err.message}`)
  } finally {
    planSaving.value = false
  }
}

// ---------- 调配额 ----------
const quotaVisible = ref(false)
const quotaTarget = ref(null)
const quotaSaving = ref(false)
const quotaFormRef = ref()
const quotaForm = reactive({ resource: '', limit: 100, period: 'monthly' })
const quotaRules = {
  resource: [{ required: true, message: '请选择或输入配额资源标识', trigger: 'change' }],
  limit: [
    { required: true, message: '请输入上限数量', trigger: 'blur' },
    { validator: (_r, v, cb) => (Number.isInteger(Number(v)) && Number(v) >= 1 ? cb() : cb(new Error('上限须为不小于 1 的正整数'))), trigger: 'blur' }
  ],
  period: [{ required: true, message: '请选择统计周期', trigger: 'change' }]
}

function openQuotaDialog(row) {
  quotaTarget.value = row
  quotaForm.resource = ''
  quotaForm.limit = 100
  quotaForm.period = 'monthly'
  quotaVisible.value = true
}

async function submitQuota() {
  await quotaFormRef.value.validate()
  quotaSaving.value = true
  try {
    await platformSetTenantQuota(quotaTarget.value.id, {
      resource: quotaForm.resource,
      limit: Number(quotaForm.limit),
      period: quotaForm.period
    })
    ElMessage.success('配额调整成功')
    quotaVisible.value = false
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`配额调整失败：${err.message}`)
  } finally {
    quotaSaving.value = false
  }
}

// ---------- 详情 ----------
const detailVisible = ref(false)
const detailLoading = ref(false)
const detail = ref(null)

async function openDetail(row) {
  detailVisible.value = true
  detailLoading.value = true
  detail.value = null
  try {
    detail.value = await platformTenantDetail(row.id)
  } catch (err) {
    ElMessage.error(`详情加载失败：${err.message}`)
  } finally {
    detailLoading.value = false
  }
}
</script>

<style scoped>
.toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 14px;
}
.stat-strip {
  display: flex;
  gap: 14px;
  margin-bottom: 14px;
}
.stat-item {
  flex: 1;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  padding: 12px 16px;
  display: flex;
  align-items: baseline;
  gap: 8px;
}
.stat-num { font-size: 22px; font-weight: 700; color: #0f172a; }
.stat-num.ok { color: #0d9488; }
.stat-num.warn { color: #f59e0b; }
.stat-num.danger { color: #ef4444; }
.stat-label { font-size: 12px; color: #64748b; }
.filter-bar {
  display: flex;
  gap: 10px;
  margin-bottom: 14px;
  flex-wrap: wrap;
}
.pager {
  display: flex;
  justify-content: flex-end;
  padding: 14px 0 4px;
}
.detail-line {
  margin: 4px 0;
  font-size: 13px;
  color: #334155;
}
.section-card.compact { margin-bottom: 12px; }
</style>

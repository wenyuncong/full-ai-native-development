<template>
  <div>
    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <h2 style="margin: 0; font-size: 16px">平台审计</h2>
        <span class="card-sub">平台管理员写操作全量审计流（fail-closed 留痕）</span>
      </div>
      <el-button @click="paged.fetchData">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- 汇总统计区 -->
    <div class="stat-strip">
      <div class="stat-item"><span class="stat-num">{{ summary.total }}</span><span class="stat-label">审计记录总数</span></div>
      <div class="stat-item"><span class="stat-num">{{ summary.distinctAdmins }}</span><span class="stat-label">操作管理员数</span></div>
      <div class="stat-item"><span class="stat-num ok">{{ summary.provision }}</span><span class="stat-label">开通租户</span></div>
      <div class="stat-item"><span class="stat-num warn">{{ summary.lifecycle }}</span><span class="stat-label">停用/恢复/封禁</span></div>
      <div class="stat-item"><span class="stat-num">{{ summary.config }}</span><span class="stat-label">套餐/配额调整</span></div>
    </div>

    <!-- 条件栏 -->
    <div class="filter-bar">
      <el-select v-model="filter.action" placeholder="平台动作" clearable style="width: 180px" @change="doSearch">
        <el-option v-for="a in actions" :key="a.value" :label="a.label" :value="a.value" />
      </el-select>
      <el-input v-model="filter.admin" placeholder="管理员账号" clearable style="width: 200px" @keyup.enter="doSearch" @clear="doSearch" />
      <el-button type="primary" plain @click="doSearch">查询</el-button>
    </div>

    <!-- 数据表格 -->
    <AsyncPanel :state="tableState" :errorText="paged.error?.message" @retry="paged.fetchData">
      <template #default>
        <el-table :data="rows" v-loading="loading" stripe>
          <el-table-column label="动作" width="150">
            <template #default="{ row }">
              <el-tag :type="actionTag(row.action)">{{ actionLabel(row.action) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="管理员" width="160">
            <template #default="{ row }">
              <div>{{ row.adminName || row.username || row.adminId || '-' }}</div>
              <div class="mono" style="font-size: 12px; color: #94a3b8">{{ row.adminId || '' }}</div>
            </template>
          </el-table-column>
          <el-table-column label="目标" min-width="200">
            <template #default="{ row }">
              <span class="mono">{{ row.targetType || '-' }} · {{ row.targetId || '-' }}</span>
            </template>
          </el-table-column>
          <el-table-column label="详情" min-width="220">
            <template #default="{ row }">
              <span style="font-size: 13px; color: #475569">{{ detailText(row.detail) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="时间" width="170">
            <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
          </el-table-column>
        </el-table>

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
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import { usePagedList } from '../../composables/useAsyncState'
import AsyncPanel from '../../components/AsyncPanel.vue'
import { formatTime } from '../../utils/format'
import { platformAudit } from '../../api/platform'
import { normalizePlatformList } from '../../api/platformClient'

const actions = [
  { value: 'provision', label: '开通租户' },
  { value: 'suspend', label: '停用' },
  { value: 'resume', label: '恢复' },
  { value: 'ban', label: '封禁' },
  { value: 'set-plan', label: '调整套餐' },
  { value: 'set-quota', label: '调整配额' }
]

const filter = reactive({ action: '', admin: '' })

const paged = usePagedList(async ({ page, pageSize, action, admin }) => {
  const payload = await platformAudit({ page, pageSize, action, admin })
  return normalizePlatformList(payload)
}, { pageSize: 20 })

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

const summary = computed(() => {
  const list = paged.list.value || []
  const admins = new Set(list.map((r) => r.adminId || r.adminName).filter(Boolean))
  return {
    total: paged.total.value,
    distinctAdmins: admins.size,
    provision: list.filter((r) => r.action === 'provision').length,
    lifecycle: list.filter((r) => ['suspend', 'resume', 'ban'].includes(r.action)).length,
    config: list.filter((r) => ['set-plan', 'set-quota'].includes(r.action)).length
  }
})

function doSearch() {
  paged.search({ action: filter.action, admin: filter.admin })
}

function actionLabel(a) {
  return actions.find((x) => x.value === a)?.label || a || '-'
}
function actionTag(a) {
  return {
    provision: 'success', suspend: 'warning', resume: 'success',
    ban: 'danger', 'set-plan': 'primary', 'set-quota': 'primary'
  }[a] || 'info'
}
function detailText(detail) {
  if (!detail) return '-'
  if (typeof detail === 'string') return detail
  try { return JSON.stringify(detail) } catch { return String(detail) }
}
</script>

<style scoped>
.toolbar { display: flex; justify-content: space-between; align-items: center; margin-bottom: 14px; }
.stat-strip { display: flex; gap: 14px; margin-bottom: 14px; }
.stat-item {
  flex: 1; background: #fff; border: 1px solid #e2e8f0; border-radius: 10px;
  padding: 12px 16px; display: flex; align-items: baseline; gap: 8px;
}
.stat-num { font-size: 20px; font-weight: 700; color: #0f172a; }
.stat-num.ok { color: #0d9488; }
.stat-num.warn { color: #f59e0b; }
.stat-label { font-size: 12px; color: #64748b; }
.filter-bar { display: flex; gap: 10px; margin-bottom: 14px; flex-wrap: wrap; }
.pager { display: flex; justify-content: flex-end; padding: 14px 0 4px; }
</style>

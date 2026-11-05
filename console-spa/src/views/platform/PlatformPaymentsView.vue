<template>
  <div>
    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <h2 style="margin: 0; font-size: 16px">支付监管</h2>
        <span class="card-sub">全平台支付流水与状态监管</span>
      </div>
      <el-button @click="paged.fetchData">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- 汇总统计区 -->
    <div class="stat-strip">
      <div class="stat-item"><span class="stat-num">{{ summary.total }}</span><span class="stat-label">流水总数</span></div>
      <div class="stat-item"><span class="stat-num ok">{{ summary.success }}</span><span class="stat-label">成功</span></div>
      <div class="stat-item"><span class="stat-num warn">{{ summary.pending }}</span><span class="stat-label">待支付</span></div>
      <div class="stat-item"><span class="stat-num danger">{{ summary.failed }}</span><span class="stat-label">失败</span></div>
      <div class="stat-item"><span class="stat-num">{{ summary.amount }}</span><span class="stat-label">成功金额（元）</span></div>
    </div>

    <!-- 条件栏 -->
    <div class="filter-bar">
      <el-input v-model="filter.keyword" placeholder="搜索流水号 / 租户" clearable style="width: 240px" @keyup.enter="doSearch" @clear="doSearch" />
      <el-select v-model="filter.status" placeholder="支付状态" clearable style="width: 140px" @change="doSearch">
        <el-option label="成功" value="success" />
        <el-option label="待支付" value="pending" />
        <el-option label="失败" value="failed" />
        <el-option label="已退款" value="refunded" />
      </el-select>
      <el-input v-model="filter.tenant" placeholder="租户 ID" clearable style="width: 180px" @keyup.enter="doSearch" @clear="doSearch" />
      <el-button type="primary" plain @click="doSearch">查询</el-button>
    </div>

    <!-- 数据表格 -->
    <AsyncPanel :state="tableState" :errorText="paged.error?.message" @retry="paged.fetchData">
      <template #default>
        <el-table :data="rows" v-loading="loading" stripe>
          <el-table-column label="流水号" min-width="180">
            <template #default="{ row }"><span class="mono">{{ row.id || row.paymentId || '-' }}</span></template>
          </el-table-column>
          <el-table-column label="租户" min-width="160">
            <template #default="{ row }">{{ row.tenantName || row.tenantId || '-' }}</template>
          </el-table-column>
          <el-table-column label="套餐" width="110">
            <template #default="{ row }"><StatusTag :value="row.plan || row.planCode || '-'" /></template>
          </el-table-column>
          <el-table-column label="金额" width="130">
            <template #default="{ row }">{{ formatFen(row.amount) }}</template>
          </el-table-column>
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <el-tag :type="payTag(row.status)">{{ payLabel(row.status) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="创建时间" width="170">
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
import StatusTag from '../../components/StatusTag.vue'
import { formatTime } from '../../utils/format'
import { platformPayments } from '../../api/platform'
import { normalizePlatformList } from '../../api/platformClient'

const filter = reactive({ keyword: '', status: '', tenant: '' })

const paged = usePagedList(async ({ page, pageSize, keyword, status, tenant }) => {
  const payload = await platformPayments({ page, pageSize, keyword, status, tenant })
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
  let amount = 0
  for (const r of list) {
    if (r.status === 'success') amount += Number(r.amount || 0)
  }
  return {
    total: paged.total.value,
    success: list.filter((r) => r.status === 'success').length,
    pending: list.filter((r) => r.status === 'pending').length,
    failed: list.filter((r) => r.status === 'failed').length,
    amount: (amount / 100).toFixed(2)
  }
})

function doSearch() {
  paged.search({ keyword: filter.keyword, status: filter.status, tenant: filter.tenant })
}

function formatFen(fen) {
  const n = Number(fen)
  if (!Number.isFinite(n)) return '-'
  return `¥${(n / 100).toFixed(2)}`
}
function payLabel(s) {
  return { success: '成功', pending: '待支付', failed: '失败', refunded: '已退款' }[s] || s || '-'
}
function payTag(s) {
  return { success: 'success', pending: 'warning', failed: 'danger', refunded: 'info' }[s] || 'info'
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
.stat-num.danger { color: #ef4444; }
.stat-label { font-size: 12px; color: #64748b; }
.filter-bar { display: flex; gap: 10px; margin-bottom: 14px; flex-wrap: wrap; }
.pager { display: flex; justify-content: flex-end; padding: 14px 0 4px; }
</style>

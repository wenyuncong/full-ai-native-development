<template>
  <div>
    <div class="page-head">
      <div>
        <h2>审计链</h2>
        <p>防篡改审计链记录，含 valid 标记与链校验汇总</p>
      </div>
      <el-button :loading="refreshing" @click="refreshAll">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- 链校验汇总 -->
    <section class="section-card compact">
      <AsyncPanel :state="chainState" :error-text="chainErrorText" @retry="retryChain">
        <div class="desc-list" style="grid-template-columns: repeat(auto-fit, minmax(160px, 1fr))">
          <div class="desc-item">
            <span class="label">链完整性</span>
            <span class="value">
              <StatusTag :value="chain ? (chain.valid ? 'ok' : 'error') : 'unknown'"
                :label="chain ? (chain.valid ? '链完整' : '链异常') : '未知'" />
            </span>
          </div>
          <div class="desc-item"><span class="label">有效记录</span><span class="value">{{ chain?.records ?? '-' }}</span></div>
          <div class="desc-item"><span class="label">遗留记录</span><span class="value">{{ chain?.legacyRecords ?? 0 }}</span></div>
          <div class="desc-item"><span class="label">最新哈希</span><span class="value mono" style="font-size: 12px">{{ chain?.latestHash || '-' }}</span></div>
          <div v-if="chain?.failure" class="desc-item">
            <span class="label">异常原因</span><span class="value" style="color: var(--danger)">{{ chain.failure }}</span>
          </div>
        </div>
      </AsyncPanel>
    </section>

    <!-- 审计记录表 -->
    <section class="section-card">
      <div class="card-head">
        <h3>审计记录</h3>
        <span class="card-sub">GET /v1/audit · 拉取 100 条后前端筛选与分页</span>
      </div>
      <div class="filter-bar">
        <el-input
          v-model="table.keyword.value"
          placeholder="搜索时间 / 命令 / 操作者 / 决策"
          clearable
          @keyup.enter="table.search"
          @clear="table.search"
        />
        <el-select v-model="table.selected.risk" placeholder="风险级别" clearable @change="table.search">
          <el-option v-for="r in riskOptions" :key="r" :label="r" :value="r" />
        </el-select>
        <el-button type="primary" plain @click="table.search">查询</el-button>
      </div>
      <div v-loading="loading">
        <el-table v-if="table.pagedRows.value.length" :data="table.pagedRows.value" stripe style="width: 100%">
          <el-table-column label="时间" width="168">
            <template #default="{ row }">{{ formatTime(row.createdAt || row.evidence?.recordedAt) }}</template>
          </el-table-column>
          <el-table-column label="命令" min-width="180">
            <template #default="{ row }">
              <code class="mono">{{ row.command || row.evidence?.command || '-' }}</code>
            </template>
          </el-table-column>
          <el-table-column label="风险级别" width="100" align="center">
            <template #default="{ row }"><StatusTag :value="row.riskLevel || row.evidence?.riskLevel || 'info'" :label="row.riskLevel || row.evidence?.riskLevel || '-'" /></template>
          </el-table-column>
          <el-table-column label="操作者" width="140">
            <template #default="{ row }">{{ row.actor || row.evidence?.actor || '-' }}</template>
          </el-table-column>
          <el-table-column label="决策" width="100" align="center">
            <template #default="{ row }">
              <StatusTag
                :value="row.decision ?? (row.evidence?.policyDecision?.allowed !== undefined ? (row.evidence.policyDecision.allowed ? 'ok' : 'error') : 'info')"
                :label="row.decision ?? (row.evidence?.policyDecision?.allowed !== undefined ? (row.evidence.policyDecision.allowed ? '已放行' : '已拒绝') : '-')" />
            </template>
          </el-table-column>
          <el-table-column label="valid" width="88" align="center">
            <template #default="{ row }">
              <StatusTag
                :value="row.valid !== undefined ? (row.valid ? 'ok' : 'error') : 'info'"
                :label="row.valid !== undefined ? (row.valid ? '有效' : '无效') : '-'" />
            </template>
          </el-table-column>
          <el-table-column label="哈希 / 前哈希" min-width="240">
            <template #default="{ row }">
              <div class="mono" style="line-height: 1.7">
                <div>hash: {{ shortHash(row.hash || row.evidence?.hash) }}</div>
                <div style="color: var(--slate-400)">prev: {{ shortHash(row.prevHash || row.evidence?.prevHash) }}</div>
              </div>
            </template>
          </el-table-column>
          <el-table-column label="结果" min-width="140">
            <template #default="{ row }">
              <span class="mono" style="font-size: 12px">{{ row.result || row.evidence?.executionId || '-' }}</span>
            </template>
          </el-table-column>
        </el-table>

        <div v-if="!loading && !table.total.value && !error" class="state-box">
          <el-icon :size="36" color="#cbd5e1"><Box /></el-icon>
          <span>暂无数据</span>
        </div>

        <el-alert v-if="error" :title="`加载失败：${error.message}`" type="error" :closable="false" show-icon>
          <template #default>
            <el-button size="small" type="primary" plain @click="refreshAll" style="margin-top: 6px">
              <el-icon style="margin-right: 6px"><Refresh /></el-icon>重试
            </el-button>
          </template>
        </el-alert>
      </div>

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
    </section>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useAsyncState } from '../composables/useAsyncState'
import { useClientTable } from '../composables/useClientTable'
import AsyncPanel from '../components/AsyncPanel.vue'
import StatusTag from '../components/StatusTag.vue'
import { formatTime } from '../utils/format'
import { auditList, auditChain } from '../api'

function shortHash(v) {
  if (!v) return '-'
  const s = String(v)
  return s.length > 16 ? `${s.slice(0, 8)}…${s.slice(-4)}` : s
}

const refreshing = ref(false)

const {
  state: chainState, data: chain, error: chainError, retry: retryChain
} = useAsyncState(auditChain, { immediate: true })
const chainErrorText = computed(() => chainError.value?.message || '审计链加载失败')

const { state, data, error, load } = useAsyncState(() => auditList({ limit: 100 }), { immediate: true })
const loading = computed(() => state.value === 'loading')

// 拉取全量（limit 100）后在前端做关键字 / 风险级别筛选与分页
const allRecords = computed(() => {
  const v = data.value
  if (Array.isArray(v?.items)) return v.items
  if (Array.isArray(v)) return v
  return []
})
const rows = computed(() => allRecords.value.map((r) => ({
  ...r,
  _risk: r.riskLevel ?? r.evidence?.riskLevel ?? '',
  _actor: r.actor ?? r.evidence?.actor ?? '',
  _command: r.command ?? r.evidence?.command ?? '',
  _decision: r.decision ?? (r.evidence?.policyDecision?.allowed !== undefined
    ? (r.evidence.policyDecision.allowed ? 'allowed' : 'denied') : '')
})))

const table = useClientTable(rows, {
  pageSize: 20,
  keywordFields: ['createdAt', 'evidence.recordedAt', '_command', '_actor', '_decision', 'result', 'evidence.executionId', 'hash', 'prevHash'],
  selectFilters: [{ key: 'risk', field: '_risk' }]
})

const riskOptions = computed(() =>
  [...new Set(table.allRows.value.map((r) => r._risk).filter(Boolean))].sort())

function refreshAll() {
  refreshing.value = true
  Promise.all([load(), retryChain()]).finally(() => { refreshing.value = false })
}
</script>

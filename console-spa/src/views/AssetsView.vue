<template>
  <div>
    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <h2>资产来源</h2>
        <span class="brand-sub">外部规则与技能来源注册表（本地治理只读）</span>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- 既有 KPI（保留） -->
    <div class="kpi-grid" style="margin-bottom: 14px">
      <KpiCard label="来源数量" :value="sources.length" icon="FolderOpened" tone="teal" />
      <KpiCard label="可读取" :value="availableCount" icon="CircleCheck" tone="green" />
    </div>

    <!-- 汇总条（随筛选结果变化） -->
    <div class="stat-strip">
      <div class="stat-item"><span class="stat-num">{{ sourceTable.summary.value.total }}</span><span class="stat-label">筛选来源</span></div>
      <div class="stat-item"><span class="stat-num ok">{{ sourceTable.summary.value.available }}</span><span class="stat-label">可读取</span></div>
      <div class="stat-item"><span class="stat-num info">{{ sourceTable.summary.value.readOnly }}</span><span class="stat-label">只读</span></div>
    </div>

    <!-- 条件栏 -->
    <div class="filter-bar">
      <el-input
        v-model="sourceTable.keyword.value"
        placeholder="搜索 来源 ID / 类型 / 属主 / 指纹"
        clearable
        @keyup.enter="sourceTable.search"
        @clear="sourceTable.search"
      />
      <el-select v-model="sourceTable.selected.kind" placeholder="类型" clearable @change="sourceTable.search">
        <el-option v-for="k in kindOptions" :key="k" :label="k" :value="k" />
      </el-select>
      <el-select v-model="sourceTable.selected.available" placeholder="可读性" clearable @change="sourceTable.search">
        <el-option label="可读取" :value="true" />
        <el-option label="不可用" :value="false" />
      </el-select>
      <el-select v-model="sourceTable.selected.readOnly" placeholder="只读" clearable @change="sourceTable.search">
        <el-option label="只读" :value="true" />
        <el-option label="可写" :value="false" />
      </el-select>
      <el-button type="primary" plain @click="sourceTable.search">查询</el-button>
    </div>

    <!-- 表格 -->
    <section class="section-card">
      <AsyncPanel :state="state" :error-text="errorText" @retry="refresh">
        <el-table :data="sourceTable.pagedRows.value" stripe style="width: 100%">
          <el-table-column label="来源 ID" min-width="180">
            <template #default="{ row }"><code class="mono">{{ row.id }}</code></template>
          </el-table-column>
          <el-table-column label="类型 / 属主" min-width="160">
            <template #default="{ row }">{{ row.kind || '-' }} · {{ row.owner || '-' }}</template>
          </el-table-column>
          <el-table-column label="可读性" width="110" align="center">
            <template #default="{ row }">
              <StatusTag :value="row.available ? 'ok' : 'error'" :label="row.available ? '可读取' : '不可用'" />
            </template>
          </el-table-column>
          <el-table-column label="只读" width="90" align="center">
            <template #default="{ row }">
              <StatusTag :value="row.readOnly ? 'ok' : 'info'" :label="row.readOnly ? '只读' : '可写'" />
            </template>
          </el-table-column>
          <el-table-column label="指纹" min-width="200">
            <template #default="{ row }">
              <span class="mono" style="font-size: 12px">
                {{ fingerprintText(row) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column label="规则 / 入口 / 技能" width="180" align="center">
            <template #default="{ row }">
              <div style="display: flex; gap: 8px; justify-content: center">
                <el-tag size="small" effect="plain">规则 {{ row.rules?.length || 0 }}</el-tag>
                <el-tag size="small" effect="plain">入口 {{ row.skillEntrypoints?.length || 0 }}</el-tag>
                <el-tag size="small" effect="plain">技能 {{ row.skills?.length || 0 }}</el-tag>
              </div>
            </template>
          </el-table-column>
        </el-table>

        <!-- 分页 -->
        <div class="pager">
          <el-pagination
            :current-page="sourceTable.page.value"
            :page-size="sourceTable.size.value"
            :total="sourceTable.total.value"
            :page-sizes="[10, 20, 50, 100]"
            layout="total, sizes, prev, pager, next, jumper"
            @current-change="sourceTable.handlePageChange"
            @size-change="sourceTable.handleSizeChange"
          />
        </div>
      </AsyncPanel>
    </section>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useAsyncState } from '../composables/useAsyncState'
import { useClientTable } from '../composables/useClientTable'
import AsyncPanel from '../components/AsyncPanel.vue'
import KpiCard from '../components/KpiCard.vue'
import StatusTag from '../components/StatusTag.vue'
import { assetSources } from '../api'

const refreshing = ref(false)
const { state, data, error, retry, load } = useAsyncState(async () => {
  const raw = await assetSources()
  return raw?.sources || []
}, { immediate: true })

const sources = computed(() => data.value || [])
const errorText = computed(() => error.value?.message || '加载失败')
const availableCount = computed(() => sources.value.filter((s) => s.available).length)

const sourceTable = useClientTable(sources, {
  pageSize: 20,
  keywordFields: ['id', 'kind', 'owner', 'fingerprint.branch', 'fingerprint.commit'],
  selectFilters: [
    { key: 'kind', field: 'kind' },
    { key: 'available', field: 'available' },
    { key: 'readOnly', field: 'readOnly' }
  ],
  summaryFn: (rows) => ({
    total: rows.length,
    available: rows.filter((r) => r.available).length,
    readOnly: rows.filter((r) => r.readOnly).length
  })
})

const kindOptions = computed(() =>
  [...new Set(sourceTable.allRows.value.map((r) => r.kind).filter(Boolean))].sort())

function fingerprintText(source) {
  const fp = source.fingerprint
  if (fp?.available) return `${fp.branch || 'detached'} · ${fp.commit}`
  return source.failure || fp?.failure || '来源不可用'
}

function refresh() {
  refreshing.value = true
  load().finally(() => { refreshing.value = false })
}
</script>

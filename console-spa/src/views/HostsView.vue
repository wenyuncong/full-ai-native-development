<template>
  <div>
    <div class="page-head">
      <div>
        <h2>接入 Host</h2>
        <p>已注册 Host 及其能力激活状态</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <AsyncPanel :state="state" :error-text="errorText" @retry="refresh">
      <template v-if="hosts.length">
        <div class="kpi-grid" style="margin-bottom: 14px">
          <KpiCard label="Host 数量" :value="hosts.length" icon="Monitor" tone="teal" />
          <KpiCard label="已激活能力" :value="activeCount" icon="CircleCheck" tone="green" />
          <KpiCard label="总能力" :value="capabilityTotal" icon="Cpu" tone="slate" />
        </div>

        <div class="filter-bar">
          <el-input
            v-model="hostTable.keyword.value"
            placeholder="搜索 Host ID / 版本 / 能力命令"
            clearable
            @keyup.enter="hostTable.search"
            @clear="hostTable.search"
          />
          <el-select v-model="hostTable.selected.status" placeholder="Host 状态" clearable @change="hostTable.search">
            <el-option v-for="s in statusOptions" :key="s" :label="s" :value="s" />
          </el-select>
          <el-button type="primary" plain @click="hostTable.search">查询</el-button>
        </div>

        <div style="display: grid; grid-template-columns: repeat(auto-fill, minmax(420px, 1fr)); gap: 14px">
          <section v-for="host in hostTable.pagedRows.value" :key="host.hostId" class="section-card" style="margin-bottom: 0">
            <div class="card-head">
              <h3><code class="mono">{{ host.hostId }}</code></h3>
              <span class="card-sub">版本 {{ host.version || '-' }}</span>
            </div>
            <div style="display: flex; flex-direction: column; gap: 8px">
              <div
                v-for="cap in host.capabilities || []"
                :key="cap.command"
                class="desc-item"
                style="flex-direction: row; align-items: center; gap: 10px; justify-content: space-between"
              >
                <div style="min-width: 0">
                  <div class="mono" style="font-size: 12px">{{ cap.command }}</div>
                  <div style="font-size: 12px; color: var(--slate-400)">风险级别 {{ cap.riskLevel || '-' }}</div>
                </div>
                <StatusTag
                  :value="cap.active ? (cap.policyAligned ? 'ok' : 'warn') : 'info'"
                  :label="cap.active ? (cap.policyAligned ? '已激活' : '策略不一致') : '仅声明'" />
              </div>
              <div v-if="!(host.capabilities || []).length" class="state-box" style="padding: 16px">
                <span style="font-size: 13px">该 Host 暂无能力声明</span>
              </div>
            </div>
          </section>
        </div>

        <div v-if="!hostTable.pagedRows.value.length" class="state-box">
          <el-icon :size="36" color="#cbd5e1"><Box /></el-icon>
          <span>没有符合条件的 Host</span>
        </div>

        <div class="pager">
          <el-pagination
            :current-page="hostTable.page.value"
            :page-size="hostTable.size.value"
            :total="hostTable.total.value"
            :page-sizes="[10, 20, 50, 100]"
            layout="total, sizes, prev, pager, next, jumper"
            @current-change="hostTable.handlePageChange"
            @size-change="hostTable.handleSizeChange"
          />
        </div>
      </template>
    </AsyncPanel>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useAsyncState } from '../composables/useAsyncState'
import { useClientTable } from '../composables/useClientTable'
import AsyncPanel from '../components/AsyncPanel.vue'
import KpiCard from '../components/KpiCard.vue'
import StatusTag from '../components/StatusTag.vue'
import { hosts as fetchHosts } from '../api'

const refreshing = ref(false)
const { state, data, error, retry, load } = useAsyncState(async () => {
  const raw = await fetchHosts()
  return raw?.items || []
}, { immediate: true })

const hosts = computed(() => data.value || [])
const errorText = computed(() => error.value?.message || '加载失败')

const capabilityTotal = computed(() => hosts.value.reduce((sum, h) => sum + (h.capabilities || []).length, 0))
const activeCount = computed(() => hosts.value.reduce((sum, h) => sum + (h.capabilities || []).filter((c) => c.active).length, 0))

// 卡片数组：客户端关键字 + 状态筛选与分页（保持卡片式呈现，KPI 仍为全量概览）
const hostRows = computed(() => hosts.value.map((h) => {
  const caps = h.capabilities || []
  const active = caps.filter((c) => c.active).length
  let status
  if (!caps.length) status = '未声明'
  else if (active === 0) status = '仅声明'
  else if (active === caps.length) status = '已激活'
  else status = '部分激活'
  return { ...h, _capsText: caps.map((c) => c.command).join(' '), _status: status }
}))
const hostTable = useClientTable(hostRows, {
  pageSize: 10,
  keywordFields: ['hostId', 'version', '_capsText'],
  selectFilters: [{ key: 'status', field: '_status' }]
})
const statusOptions = computed(() =>
  [...new Set(hostTable.allRows.value.map((r) => r._status).filter(Boolean))].sort())

function refresh() {
  refreshing.value = true
  load().finally(() => { refreshing.value = false })
}
</script>

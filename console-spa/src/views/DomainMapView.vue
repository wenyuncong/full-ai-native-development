<template>
  <div>
    <div class="page-head">
      <div>
        <h2>领域 / 能力地图</h2>
        <p>从项目上下文与能力面声明派生的只读领域地图</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <AsyncPanel :state="state" :error-text="errorText" @retry="refresh">
      <template v-if="hasData">
        <div class="kpi-grid" style="margin-bottom: 14px">
          <KpiCard label="领域" :value="domains.length" icon="OfficeBuilding" tone="teal" />
          <KpiCard label="能力面" :value="capabilities.length" icon="Cpu" tone="cyan" />
          <KpiCard label="已激活能力" :value="activeCount" icon="CircleCheck" tone="green" />
          <KpiCard label="跨域关系" :value="relationships.length" icon="Share" tone="slate" />
        </div>

        <el-alert
          v-if="dataIssue"
          :title="dataIssue"
          type="warning"
          :closable="false"
          show-icon
          style="margin-bottom: 14px"
        />
        <div style="display: grid; grid-template-columns: 1.4fr 1fr; gap: 18px">
          <!-- 关系图 -->
          <section class="section-card">
            <div class="card-head">
              <h3>领域关系图</h3>
              <span class="card-sub">依赖 / 供给 / 归属</span>
            </div>
            <EChart v-if="graphOption" :option="graphOption" small style="height: 360px" />
          </section>

          <!-- 领域卡片 -->
          <section class="section-card">
            <div class="card-head">
              <h3>领域卡片</h3>
              <span class="card-sub">{{ domains.length }} 个领域</span>
            </div>
            <div style="display: flex; flex-direction: column; gap: 10px; max-height: 360px; overflow-y: auto">
              <div v-for="domain in domainCards" :key="domain.id" class="section-card compact" style="margin-bottom: 0">
                <div class="card-head" style="margin-bottom: 6px">
                  <h3><code class="mono">{{ domain.id }}</code> · {{ domain.name }}</h3>
                  <span class="card-sub">{{ (domain.capabilityRefs || []).length }} 能力</span>
                </div>
                <p style="margin: 0 0 8px; font-size: 13px; color: var(--slate-500)">{{ domain.description || '未声明' }}</p>
                <div style="display: flex; flex-wrap: wrap; gap: 6px">
                  <el-tag v-for="ref in domain.capabilityRefs || []" :key="ref" size="small" effect="plain" class="mono">{{ ref }}</el-tag>
                  <span v-if="!(domain.capabilityRefs || []).length" style="font-size: 12px; color: var(--slate-400)">未声明能力引用</span>
                </div>
              </div>
            </div>
          </section>
        </div>

        <!-- 能力面明细 -->
        <section class="section-card">
          <div class="card-head">
            <h3>能力面明细</h3>
            <span class="card-sub">{{ capabilities.length }} 个能力面 · 筛选后 {{ capTable.total.value }} 条</span>
          </div>
          <div class="stat-strip">
            <div class="stat-item"><span class="stat-num">{{ capTable.summary.value.total }}</span><span class="stat-label">能力面（筛选后）</span></div>
            <div class="stat-item"><span class="stat-num ok">{{ capTable.summary.value.active }}</span><span class="stat-label">已激活</span></div>
            <div class="stat-item"><span class="stat-num danger">{{ capTable.summary.value.high }}</span><span class="stat-label">高风险</span></div>
            <div class="stat-item"><span class="stat-num warn">{{ capTable.summary.value.medium }}</span><span class="stat-label">中风险</span></div>
          </div>
          <div class="filter-bar">
            <el-input
              v-model="capTable.keyword.value"
              placeholder="搜索能力 ID / 命令 / 所属领域"
              clearable
              @keyup.enter="capTable.search"
              @clear="capTable.search"
            />
            <el-select v-model="capTable.selected.domain" placeholder="所属领域" clearable @change="capTable.search">
              <el-option v-for="d in domainOptions" :key="d" :label="d" :value="d" />
            </el-select>
            <el-select v-model="capTable.selected.risk" placeholder="风险级别" clearable @change="capTable.search">
              <el-option label="低风险" value="low" />
              <el-option label="中风险" value="medium" />
              <el-option label="高风险" value="high" />
            </el-select>
            <el-select v-model="capTable.selected.active" placeholder="状态" clearable @change="capTable.search">
              <el-option label="已激活" value="已激活" />
              <el-option label="未激活" value="未激活" />
            </el-select>
            <el-button type="primary" plain @click="capTable.search">查询</el-button>
          </div>
          <el-table :data="capTable.pagedRows.value" stripe>
            <el-table-column label="能力 ID" min-width="160">
              <template #default="{ row }"><code class="mono">{{ row.id }}</code></template>
            </el-table-column>
            <el-table-column label="命令" min-width="200">
              <template #default="{ row }"><code class="mono">{{ row.command || '-' }}</code></template>
            </el-table-column>
            <el-table-column label="所属领域" width="120">
              <template #default="{ row }"><code class="mono">{{ row.domainRef || '-' }}</code></template>
            </el-table-column>
            <el-table-column label="风险级别" width="110" align="center">
              <template #default="{ row }">
                <StatusTag :value="normalizeRiskLevel(row.riskLevel) || 'info'" :label="riskLabel(row.riskLevel)" />
              </template>
            </el-table-column>
            <el-table-column label="状态" width="100" align="center">
              <template #default="{ row }">
                <StatusTag :value="row.active ? 'ok' : 'info'" :label="row.active ? '已激活' : '未激活'" />
              </template>
            </el-table-column>
          </el-table>
          <div class="pager">
            <el-pagination
              :current-page="capTable.page.value"
              :page-size="capTable.size.value"
              :total="capTable.total.value"
              :page-sizes="[10, 20, 50, 100]"
              layout="total, sizes, prev, pager, next, jumper"
              @current-change="capTable.handlePageChange"
              @size-change="capTable.handleSizeChange"
            />
          </div>
        </section>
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
import EChart from '../components/EChart.vue'
import { taskpackDomainMap } from '../api'

const refreshing = ref(false)
const { state, data, error, retry, load } = useAsyncState(taskpackDomainMap, { immediate: true })
const errorText = computed(() => error.value?.message || '加载失败')

const domains = computed(() => data.value?.domains || [])
const capabilities = computed(() => data.value?.capabilities || [])
const relationships = computed(() => data.value?.relationships || [])
const hasData = computed(() => domains.value.length || capabilities.value.length)
const activeCount = computed(() => capabilities.value.filter((c) => c.active).length)
const domainCards = computed(() => domains.value.map((domain) => ({
  ...domain,
  capabilityRefs: capabilities.value
    .filter((capability) => capability.domainRef === domain.id)
    .map((capability) => capability.id)
    .filter(Boolean)
})))

// 能力面明细表：客户端关键字 / 领域 / 风险 / 状态筛选与分页（图谱与 KPI 保留全量）
const capRows = computed(() => capabilities.value.map((c) => ({
  ...c,
  _risk: normalizeRiskLevel(c.riskLevel) || '',
  _active: c.active ? '已激活' : '未激活'
})))
function capSummary(rs) {
  return {
    total: rs.length,
    active: rs.filter((r) => r.active).length,
    high: rs.filter((r) => r._risk === 'high').length,
    medium: rs.filter((r) => r._risk === 'medium').length
  }
}
const capTable = useClientTable(capRows, {
  pageSize: 10,
  keywordFields: ['id', 'command', 'domainRef'],
  selectFilters: [
    { key: 'domain', field: 'domainRef' },
    { key: 'risk', field: '_risk' },
    { key: 'active', field: '_active' }
  ],
  summaryFn: capSummary
})
const domainOptions = computed(() =>
  [...new Set(capTable.allRows.value.map((r) => r.domainRef).filter(Boolean))].sort())

// 后端能力面数据存在重复/空 ID 时给出透明提示（ECharts graph 要求节点 ID 唯一）
const dataIssue = computed(() => {
  const ids = capabilities.value.map((c) => c.id)
  const dup = ids.some((id, i) => !id || ids.indexOf(id) !== i)
  return dup ? '后端能力面数据存在重复或空 ID，已自动唯一化后展示，明细表保留原始 ID' : ''
})

// 风险等级归一：L0→low、L1→medium、L2→high；已是标准值则原样保留
function normalizeRiskLevel(level) {
  return { L0: 'low', L1: 'medium', L2: 'high', low: 'low', medium: 'medium', high: 'high' }[level] || level || ''
}
function riskLabel(level) {
  const std = normalizeRiskLevel(level)
  return { low: '低风险', medium: '中风险', high: '高风险' }[std] || std || '-'
}

const graphOption = computed(() => {
  const nodes = []
  const categories = [{ name: '领域' }, { name: '能力' }]
  const domainSet = new Set(domains.value.map((d) => d.id))

  // 能力节点 ID 唯一化：重复或空 ID 追加序号，避免 ECharts graph 崩溃
  const rawToUids = new Map()
  const capNodes = capabilities.value.map((c, i) => {
    const raw = c.id || 'cap_'
    let uid = raw
    if (rawToUids.has(raw)) {
      uid = `${raw}#${rawToUids.get(raw).length + 1}`
    } else {
      rawToUids.set(raw, [])
    }
    rawToUids.get(raw).push(uid)
    return {
      id: uid,
      name: c.command || uid,
      symbolSize: 24,
      category: 1,
      itemStyle: { color: c.active ? '#0ea5e9' : '#94a3b8' },
      label: { color: '#475569', fontSize: 11 }
    }
  })

  domains.value.forEach((d) => {
    nodes.push({
      id: d.id,
      name: `${d.name}(${d.id})`,
      symbolSize: 44,
      category: 0,
      itemStyle: { color: '#0d9488' },
      label: { color: '#0f766e', fontWeight: 600 }
    })
  })
  nodes.push(...capNodes)

  const links = []
  relationships.value.forEach((r) => {
    links.push({
      source: r.from,
      target: r.to,
      value: 1,
      label: { show: true, formatter: relTypeLabel(r.type), fontSize: 10, color: '#64748b' }
    })
  })
  // 能力归属领域：domainRef 边（对唯一化后的每个节点各连一条）
  capabilities.value.forEach((c) => {
    if (c.domainRef && domainSet.has(c.domainRef)) {
      const uids = rawToUids.get(c.id || 'cap_') || []
      uids.forEach((uid) => {
        links.push({
          source: c.domainRef,
          target: uid,
          value: 1,
          lineStyle: { type: 'dashed', opacity: 0.4 }
        })
      })
    }
  })

  return {
    tooltip: {},
    legend: { bottom: 0, data: ['领域', '能力'], textStyle: { color: '#64748b', fontSize: 12 } },
    series: [{
      type: 'graph',
      layout: 'force',
      data: nodes,
      links,
      categories,
      roam: true,
      draggable: true,
      force: { repulsion: 420, edgeLength: [110, 190], gravity: 0.08 },
      label: { show: true, position: 'right', formatter: ({ name }) => truncateLabel(name) },
      lineStyle: { color: '#cbd5e1', width: 1.5, curveness: 0.12 },
      emphasis: { focus: 'adjacency', lineStyle: { width: 3 } }
    }]
  }
})

function truncateLabel(value, max = 14) {
  const text = String(value || '')
  return text.length > max ? `${text.slice(0, max)}…` : text
}

function relTypeLabel(type) {
  return { depends: '依赖', feeds: '供给', owns: '归属' }[type] || type || ''
}

function refresh() {
  refreshing.value = true
  load().finally(() => { refreshing.value = false })
}
</script>

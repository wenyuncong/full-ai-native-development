<template>
  <div>
    <div class="page-head">
      <div>
        <h2>资产来源</h2>
        <p>外部规则与技能来源注册表</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <AsyncPanel :state="state" :error-text="errorText" @retry="refresh">
      <template v-if="sources.length">
        <div class="kpi-grid" style="margin-bottom: 14px">
          <KpiCard label="来源数量" :value="sources.length" icon="FolderOpened" tone="teal" />
          <KpiCard label="可读取" :value="availableCount" icon="CircleCheck" tone="green" />
        </div>

        <el-table :data="sources" stripe>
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
      </template>
    </AsyncPanel>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useAsyncState } from '../composables/useAsyncState'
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

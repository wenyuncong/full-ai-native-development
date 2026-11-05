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

        <div style="display: grid; grid-template-columns: repeat(auto-fill, minmax(420px, 1fr)); gap: 14px">
          <section v-for="host in hosts" :key="host.hostId" class="section-card" style="margin-bottom: 0">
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

function refresh() {
  refreshing.value = true
  load().finally(() => { refreshing.value = false })
}
</script>

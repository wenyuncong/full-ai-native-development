<template>
  <div>
    <!-- 工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <h2 style="margin: 0; font-size: 16px">套餐管理</h2>
        <span class="card-sub">预置套餐只读展示；手动调租户套餐请到「租户治理」</span>
      </div>
      <el-button @click="reload">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <AsyncPanel :state="state" :errorText="error?.message" @retry="retry">
    <el-alert
      type="info"
      :closable="false"
      show-icon
      style="margin-bottom: 16px"
      title="首期不做可视化改价：套餐配置由后端环境变量与预置表维护，本页仅做只读展示；如需调整某租户套餐，请前往「租户治理 → 调套餐」。"
    />

    <!-- 套餐卡片（只读预置） -->
    <div class="plan-grid">
      <section v-for="p in plans" :key="p.code" class="plan-card" :class="{ featured: p.code === 'pro' }">
        <div class="plan-head">
          <h3>{{ p.name }}</h3>
          <span class="plan-code mono">{{ p.code }}</span>
        </div>
        <div class="plan-price">¥{{ p.price / 100 }}<span class="plan-unit">/月</span></div>
        <p class="plan-desc">{{ p.desc }}</p>
        <ul class="plan-highlights">
          <li v-for="h in p.highlights" :key="h">{{ h }}</li>
        </ul>
        <div class="plan-quotas">
          <div v-for="(v, k) in p.quotas" :key="k" class="plan-quota">
            <span class="q-label">{{ k }}</span>
            <span class="q-value">{{ v }}</span>
          </div>
        </div>
      </section>
    </div>

    <!-- 数据汇总/统计区 -->
    <div class="stat-strip">
      <div class="stat-item"><span class="stat-num">{{ plans.length }}</span><span class="stat-label">预置套餐数</span></div>
      <div class="stat-item"><span class="stat-num">¥{{ totalMonthlyPrice }}</span><span class="stat-label">三档月费合计</span></div>
      <div class="stat-item"><span class="stat-num ok">只读</span><span class="stat-label">改价方式</span></div>
    </div>

    <p class="hint">注：本页套餐为后端预置数据（free / standard / pro），不通过前端写入；租户套餐调整在租户治理中按租户单独设置，每次调整均落平台审计。</p>
    </AsyncPanel>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { Refresh } from '@element-plus/icons-vue'
import { useAsyncState } from '../../composables/useAsyncState'
import AsyncPanel from '../../components/AsyncPanel.vue'
import { saasPlans } from '../../api'

const { state, data, error, retry } = useAsyncState(async () => {
  const raw = await saasPlans()
  return raw?.items || []
}, { immediate: true })

const plans = computed(() => (data.value || []).map((plan) => ({
  ...plan,
  desc: `${plan.name}预置套餐，能力、价格与配额均来自后端目录。`,
  highlights: plan.features || [],
  quotas: Object.fromEntries((plan.quotas || []).map((quota) => [
    quota.resource,
    `${quota.limit === 0 ? '不限' : quota.limit} / ${quota.period}`
  ]))
})))
const totalMonthlyPrice = computed(() => plans.value.reduce((sum, plan) => sum + plan.price / 100, 0))

function reload() {
  retry()
}
</script>

<style scoped>
.toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 14px;
}
.plan-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 16px;
  margin-bottom: 18px;
}
@media (max-width: 1100px) {
  .plan-grid { grid-template-columns: 1fr; }
}
.plan-card {
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  padding: 22px;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.05);
}
.plan-card.featured {
  border-color: #0d9488;
  box-shadow: 0 4px 14px rgba(13, 148, 136, 0.15);
}
.plan-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.plan-head h3 { margin: 0; font-size: 17px; color: #0f172a; }
.plan-code { font-size: 12px; color: #94a3b8; }
.plan-price {
  font-size: 30px;
  font-weight: 700;
  color: #0d9488;
  margin: 12px 0 6px;
}
.plan-unit { font-size: 13px; color: #94a3b8; font-weight: 400; }
.plan-desc { font-size: 13px; color: #64748b; margin: 0 0 12px; }
.plan-highlights {
  padding-left: 18px;
  margin: 0 0 14px;
  color: #334155;
  font-size: 13px;
  line-height: 1.9;
}
.plan-quotas {
  border-top: 1px dashed #e2e8f0;
  padding-top: 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.plan-quota { display: flex; justify-content: space-between; font-size: 13px; }
.q-label { color: #64748b; }
.q-value { color: #0f172a; font-weight: 600; }
.stat-strip { display: flex; gap: 14px; }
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
.stat-num { font-size: 20px; font-weight: 700; color: #0f172a; }
.stat-num.ok { color: #0d9488; }
.stat-label { font-size: 12px; color: #64748b; }
.hint { font-size: 12px; color: #94a3b8; margin-top: 14px; }
</style>

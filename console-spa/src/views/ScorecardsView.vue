<template>
  <div>
    <div class="page-head">
      <div>
        <h2>治理评分卡</h2>
        <p>将审计链与证据汇总为可打分、可路由的治理评分视图</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <AsyncPanel :state="state" :error-text="errorText" @retry="refresh">
      <template v-if="scoreCards.length">
        <!-- 总分 -->
        <section class="section-card" style="display: flex; align-items: center; justify-content: space-between; gap: 18px; flex-wrap: wrap">
          <div>
            <div style="font-size: 13px; color: var(--slate-500)">治理总分</div>
            <div style="font-size: 34px; font-weight: 700; line-height: 1.2" :style="{ color: totalColor }">
              {{ totalScore === null ? '-' : totalScore }}
            </div>
            <div style="margin-top: 6px">
              <StatusTag :value="totalStatus.value" :label="`等级 ${totalStatus.grade} · ${totalStatus.text}`" />
            </div>
          </div>
          <div style="font-size: 12px; color: var(--slate-400); max-width: 480px; line-height: 1.7">
            评分由审计链完整性、任务完成率、能力面健康、Host 激活、资产可读与审计放行等维度加权得出；
            点击任意评分卡可跳转到对应治理页面。
          </div>
        </section>

        <!-- 评分卡网格 -->
        <div style="display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 14px">
          <div
            v-for="card in scoreCards"
            :key="card.key"
            class="score-card"
            :class="{ clickable: card.route }"
            @click="card.route && router.push({ name: card.route })"
          >
            <div class="score-card-head">
              <span class="score-icon" :class="card.tone"><el-icon :size="18"><component :is="card.icon" /></el-icon></span>
              <div>
                <div class="score-title">{{ card.title }}</div>
                <div class="score-sub">{{ card.subtitle }}</div>
              </div>
            </div>
            <div class="score-value" :style="{ color: card.color }">{{ card.score === null ? '—' : card.score }}</div>
            <div style="display: flex; align-items: center; justify-content: space-between; gap: 8px">
              <StatusTag v-if="card.score !== null" :value="card.statusValue" :label="card.gradeText" />
              <span v-else style="font-size: 12px; color: var(--slate-400)">数据不可用</span>
              <span style="font-size: 11px; color: var(--slate-300)">{{ card.summary }}</span>
            </div>
          </div>
        </div>
      </template>
    </AsyncPanel>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useAsyncState } from '../composables/useAsyncState'
import AsyncPanel from '../components/AsyncPanel.vue'
import StatusTag from '../components/StatusTag.vue'
import {
  governanceStatus, auditChain, auditList, missions, hosts, assetSources,
  saasSubscription, saasUsage
} from '../api'

const router = useRouter()
const auth = useAuthStore()

const refreshing = ref(false)

function gradeOf(score) {
  if (score === null) return { value: 'info', grade: 'N/A', text: '数据不可用' }
  if (score >= 85) return { value: 'ok', grade: 'A', text: '优' }
  if (score >= 70) return { value: 'ok', grade: 'B', text: '良' }
  if (score >= 50) return { value: 'warn', grade: 'C', text: '中' }
  return { value: 'error', grade: 'D', text: '差' }
}

function scoreColor(score) {
  if (score === null) return 'var(--slate-400)'
  if (score >= 85) return 'var(--ok)'
  if (score >= 70) return 'var(--brand-600)'
  if (score >= 50) return 'var(--warn)'
  return 'var(--danger)'
}

async function loadAll() {
  const [gov, chain, audit, missionList, hostList, assetCatalog] = await Promise.all([
    governanceStatus().catch(() => null),
    auditChain().catch(() => null),
    auditList({ limit: 100 }).catch(() => null),
    missions().catch(() => null),
    hosts().catch(() => null),
    assetSources().catch(() => null)
  ])
  let sub = null
  let usage = null
  if (auth.isSaaS) {
    ;[sub, usage] = await Promise.all([
      saasSubscription().catch(() => null),
      saasUsage().catch(() => null)
    ])
  }
  return { gov, chain, audit, missionList, hostList, assetCatalog, sub, usage }
}

const { state, data, error, retry, load } = useAsyncState(loadAll, { immediate: true })
const errorText = computed(() => error.value?.message || '加载失败')

const scoreCards = computed(() => {
  const d = data.value
  if (!d) return []
  const cards = []

  // 1. 审计链完整性
  const chain = d.chain || d.gov?.auditChain || null
  let chainScore = null
  if (chain) {
    if (chain.valid) chainScore = (chain.records || 0) > 0 ? 100 : 50
    else chainScore = 20
  }
  const chainGrade = gradeOf(chainScore)
  cards.push({
    key: 'chain', title: '审计链完整性', subtitle: 'GET /v1/audit/chain',
    icon: 'Notebook', tone: 'teal',
    score: chainScore, color: scoreColor(chainScore),
    statusValue: chainGrade.value, gradeText: chainGrade.grade === 'N/A' ? '无数据' : `${chainGrade.grade} 级`,
    summary: chain ? `${chain.records || 0} 条 · ${chain.legacyRecords || 0} 遗留` : '无数据',
    route: 'audit'
  })

  // 2. 任务完成率
  const missionsItems = d.missionList?.items || []
  let taskScore = null
  if (missionsItems.length) {
    const all = missionsItems.flatMap((m) => m.tasks || [])
    if (all.length) {
      const done = all.filter((t) => /done|completed|success|finished/.test(String(t.status || '').toLowerCase())).length
      taskScore = Math.round((done / all.length) * 100)
    }
  }
  const taskGrade = gradeOf(taskScore)
  cards.push({
    key: 'tasks', title: '任务完成率', subtitle: 'GET /v1/missions',
    icon: 'Tickets', tone: 'cyan',
    score: taskScore, color: scoreColor(taskScore),
    statusValue: taskGrade.value,
    gradeText: taskGrade.grade === 'N/A' ? '无数据' : `${taskGrade.grade} 级`,
    summary: missionsItems.length ? `${missionsItems.length} 个任务包` : '无任务包',
    route: 'missions'
  })

  // 3. 能力面健康（激活率 + 风险权重）
  const caps = d.gov?.capabilities || d.missionList?.items?.flatMap((m) => m.capabilities || []) || []
  let capScore = null
  if (caps.length) {
    const active = caps.filter((c) => c.active).length
    const highRisk = caps.filter((c) => c.riskLevel === 'high').length
    capScore = Math.round(Math.min(100, (active / caps.length) * 70 + Math.max(0, 1 - highRisk / caps.length) * 30))
  }
  const capGrade = gradeOf(capScore)
  cards.push({
    key: 'capabilities', title: '能力面健康', subtitle: 'GET /v1/governance/status',
    icon: 'Cpu', tone: 'slate',
    score: capScore, color: scoreColor(capScore),
    statusValue: capGrade.value,
    gradeText: capGrade.grade === 'N/A' ? '无数据' : `${capGrade.grade} 级`,
    summary: caps.length ? `${caps.filter((c) => c.active).length}/${caps.length} 激活` : '无能力面',
    route: 'overview'
  })

  // 4. Host 激活
  const hostItems = d.hostList?.items || []
  let hostScore = null
  const hostCaps = hostItems.flatMap((h) => h.capabilities || [])
  if (hostCaps.length) {
    hostScore = Math.round((hostCaps.filter((c) => c.active).length / hostCaps.length) * 100)
  }
  const hostGrade = gradeOf(hostScore)
  cards.push({
    key: 'hosts', title: 'Host 激活率', subtitle: 'GET /v1/hosts',
    icon: 'Monitor', tone: 'green',
    score: hostScore, color: scoreColor(hostScore),
    statusValue: hostGrade.value,
    gradeText: hostGrade.grade === 'N/A' ? '无数据' : `${hostGrade.grade} 级`,
    summary: hostCaps.length ? `${hostCaps.filter((c) => c.active).length}/${hostCaps.length}` : '无 Host 能力',
    route: 'hosts'
  })

  // 5. 资产可读性
  const sources = d.assetCatalog?.sources || []
  let assetScore = null
  if (sources.length) {
    assetScore = Math.round((sources.filter((s) => s.available).length / sources.length) * 100)
  }
  const assetGrade = gradeOf(assetScore)
  cards.push({
    key: 'assets', title: '资产可读性', subtitle: 'GET /v1/assets/sources',
    icon: 'FolderOpened', tone: 'amber',
    score: assetScore, color: scoreColor(assetScore),
    statusValue: assetGrade.value,
    gradeText: assetGrade.grade === 'N/A' ? '无数据' : `${assetGrade.grade} 级`,
    summary: sources.length ? `${sources.filter((s) => s.available).length}/${sources.length} 可读` : '无来源',
    route: 'assets'
  })

  // 6. 审计放行率（从审计记录统计）
  const auditItems = d.audit?.items || []
  let decisionScore = null
  if (auditItems.length) {
    const withDecision = auditItems.filter((r) => r.evidence?.policyDecision?.allowed !== undefined)
    if (withDecision.length) {
      const allowed = withDecision.filter((r) => r.evidence.policyDecision.allowed).length
      decisionScore = Math.round((allowed / withDecision.length) * 100)
    }
  }
  const decisionGrade = gradeOf(decisionScore)
  cards.push({
    key: 'decisions', title: '审计放行率', subtitle: 'GET /v1/audit',
    icon: 'Stamp', tone: 'slate',
    score: decisionScore, color: scoreColor(decisionScore),
    statusValue: decisionGrade.value,
    gradeText: decisionGrade.grade === 'N/A' ? '无数据' : `${decisionGrade.grade} 级`,
    summary: auditItems.length ? `${auditItems.length} 条记录` : '无审计记录',
    route: 'audit'
  })

  // SaaS 维度
  if (auth.isSaaS) {
    const sub = d.sub
    let subScore = null
    if (sub) {
      subScore = { active: 100, canceled: 60, past_due: 40 }[sub.status] ?? 50
    }
    const subGrade = gradeOf(subScore)
    cards.push({
      key: 'subscription', title: '订阅健康', subtitle: 'GET /v1/saas/subscription',
      icon: 'CreditCard', tone: 'teal',
      score: subScore, color: scoreColor(subScore),
      statusValue: subGrade.value,
      gradeText: subGrade.grade === 'N/A' ? '无数据' : `${subGrade.grade} 级`,
      summary: sub ? sub.plan : '无订阅',
      route: 'subscription'
    })

    const usageItems = d.usage?.items || []
    let quotaScore = null
    if (usageItems.length) {
      const pcts = usageItems
        .map((u) => {
          const limit = u.limit ?? u.quotaLimit ?? 0
          const amount = u.amount ?? u.current ?? 0
          return limit ? Math.min((amount / limit) * 100, 100) : null
        })
        .filter((v) => v !== null)
      if (pcts.length) {
        const avg = pcts.reduce((a, b) => a + b, 0) / pcts.length
        quotaScore = Math.round(100 - avg)
      }
    }
    const quotaGrade = gradeOf(quotaScore)
    cards.push({
      key: 'quota', title: '配额余量', subtitle: 'GET /v1/saas/usage',
      icon: 'PieChart', tone: 'cyan',
      score: quotaScore, color: scoreColor(quotaScore),
      statusValue: quotaGrade.value,
      gradeText: quotaGrade.grade === 'N/A' ? '无数据' : `${quotaGrade.grade} 级`,
      summary: usageItems.length ? `${usageItems.length} 项资源` : '无用量',
      route: 'quota'
    })
  }

  return cards
})

const totalScore = computed(() => {
  const scores = scoreCards.value.map((c) => c.score).filter((s) => s !== null)
  if (!scores.length) return null
  return Math.round(scores.reduce((a, b) => a + b, 0) / scores.length)
})

const totalStatus = computed(() => {
  const grade = gradeOf(totalScore.value)
  return { value: grade.value, grade: grade.grade, text: grade.text }
})

const totalColor = computed(() => scoreColor(totalScore.value))

function refresh() {
  refreshing.value = true
  load().finally(() => { refreshing.value = false })
}
</script>

<style scoped>
.score-card {
  background: #fff;
  border: 1px solid var(--slate-200);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-card);
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  transition: transform 0.12s ease, box-shadow 0.12s ease;
}

.score-card.clickable {
  cursor: pointer;
}

.score-card.clickable:hover {
  transform: translateY(-2px);
  box-shadow: var(--shadow-pop);
  border-color: var(--brand-200);
}

.score-card-head {
  display: flex;
  align-items: center;
  gap: 10px;
}

.score-icon {
  width: 34px;
  height: 34px;
  border-radius: 9px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
}

.score-icon.teal { background: var(--brand-50); color: var(--brand-700); }
.score-icon.slate { background: var(--slate-100); color: var(--slate-600); }
.score-icon.green { background: #f0fdf4; color: var(--ok); }
.score-icon.amber { background: #fffbeb; color: var(--warn); }
.score-icon.cyan { background: #ecfeff; color: var(--info); }

.score-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--slate-800);
}

.score-sub {
  font-size: 11px;
  color: var(--slate-400);
  font-family: "Cascadia Code", Consolas, monospace;
}

.score-value {
  font-size: 30px;
  font-weight: 700;
  line-height: 1.1;
}
</style>

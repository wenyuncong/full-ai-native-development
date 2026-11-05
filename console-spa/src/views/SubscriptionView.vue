<template>
  <div>
    <div class="page-head">
      <div>
        <h2>订阅管理</h2>
        <p>当前订阅与套餐升级/到期取消</p>
      </div>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <!-- 当前订阅 -->
    <section class="section-card">
      <div class="card-head">
        <h3>当前订阅</h3>
        <span class="card-sub">GET /v1/saas/subscription</span>
      </div>
      <AsyncPanel :state="subState" :error-text="subErrorText" @retry="loadSub">
        <div class="desc-list" v-if="subscription">
          <div class="desc-item">
            <span class="label">套餐</span>
            <span class="value"><StatusTag :value="subscription.plan" :label="planLabel(subscription.plan)" /></span>
          </div>
          <div class="desc-item">
            <span class="label">状态</span>
            <span class="value"><StatusTag :value="subscription.status" /></span>
          </div>
          <div class="desc-item"><span class="label">当前周期开始</span><span class="value">{{ formatTime(subscription.currentPeriodStart) }}</span></div>
          <div class="desc-item"><span class="label">当前周期结束</span><span class="value">{{ formatTime(subscription.currentPeriodEnd) }}</span></div>
          <div class="desc-item">
            <span class="label">到期取消</span>
            <span class="value"><StatusTag :value="subscription.cancelAtPeriodEnd ? 'warn' : 'ok'" :label="subscription.cancelAtPeriodEnd ? '已开启到期取消' : '未开启'" /></span>
          </div>
          <div class="desc-item"><span class="label">创建时间</span><span class="value">{{ formatTime(subscription.createdAt) }}</span></div>
        </div>
      </AsyncPanel>
    </section>

    <!-- 套餐与升级 -->
    <section class="section-card">
      <div class="card-head">
        <h3>套餐选择</h3>
        <span class="card-sub">GET /v1/saas/plans</span>
      </div>
      <AsyncPanel :state="plansState" :error-text="plansErrorText" @retry="loadPlans">
        <div style="display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 14px">
          <div v-for="plan in plans" :key="plan.code" class="section-card compact" style="margin-bottom: 0; border: 2px solid" :style="{ borderColor: plan.code === subscription?.plan ? 'var(--brand-500)' : 'var(--slate-200)' }">
            <div class="card-head" style="margin-bottom: 8px">
              <h3>{{ plan.name }}</h3>
              <span v-if="plan.code === subscription?.plan" class="card-sub" style="color: var(--brand-700)">当前套餐</span>
            </div>
            <div style="font-size: 20px; font-weight: 700; color: var(--slate-900); margin-bottom: 10px">
              {{ plan.price === 0 ? '免费' : `${formatMoney(plan.price)}/${plan.period || '月'}` }}
            </div>
            <div style="display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 12px">
              <el-tag v-for="feature in plan.features || []" :key="feature" size="small" effect="plain">{{ feature }}</el-tag>
              <el-tag v-if="!(plan.features || []).length" size="small" effect="plain">基础能力</el-tag>
            </div>
            <div v-if="(plan.quotas || []).length" style="font-size: 12px; color: var(--slate-500); margin-bottom: 12px">
              <div v-for="q in plan.quotas" :key="q.resource" style="padding: 2px 0">
                {{ q.resource }}：{{ q.limit === 0 ? '无限' : `${q.limit}/${q.period}` }}
              </div>
            </div>
            <el-button
              v-if="auth.isAdmin && plan.code !== subscription?.plan"
              type="primary"
              plain
              style="width: 100%"
              :loading="upgrading === plan.code"
              @click="upgrade(plan)"
            >
              升级到 {{ plan.name }}
            </el-button>
            <el-tag v-if="!auth.isAdmin && plan.code !== subscription?.plan" size="small" type="info" effect="plain" style="width: 100%; justify-content: center">
              仅管理员可操作
            </el-tag>
          </div>
        </div>
      </AsyncPanel>
    </section>

    <!-- 取消订阅 -->
    <section class="section-card compact" v-if="auth.isAdmin">
      <div style="display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap">
        <div>
          <div style="font-weight: 600; color: var(--slate-800)">到期取消订阅</div>
          <div style="font-size: 12px; color: var(--slate-400)">取消后当前周期继续有效，到期自动降级为免费版</div>
        </div>
        <el-button type="danger" plain :loading="canceling" :disabled="!!subscription?.cancelAtPeriodEnd" @click="cancelSubscription">
          {{ subscription?.cancelAtPeriodEnd ? '已开启到期取消' : '取消订阅' }}
        </el-button>
      </div>
    </section>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAuthStore } from '../stores/auth'
import { useAsyncState } from '../composables/useAsyncState'
import AsyncPanel from '../components/AsyncPanel.vue'
import StatusTag from '../components/StatusTag.vue'
import { formatTime, formatMoney, planLabel } from '../utils/format'
import { saasSubscription, saasPlans, saasUpgrade, saasCancelSubscription } from '../api'

const auth = useAuthStore()
const refreshing = ref(false)
const upgrading = ref('')
const canceling = ref(false)

const {
  state: subState, data: subscription, error: subError, retry: retrySub, load: loadSub
} = useAsyncState(saasSubscription, { immediate: true })
const {
  state: plansState, data: plansData, error: plansError, retry: retryPlans, load: loadPlans
} = useAsyncState(async () => {
  const raw = await saasPlans()
  return raw?.items || []
}, { immediate: true })

const subErrorText = computed(() => subError.value?.message || '订阅加载失败')
const plansErrorText = computed(() => plansError.value?.message || '套餐加载失败')
const plans = computed(() => plansData.value || [])

async function upgrade(plan) {
  try {
    await ElMessageBox.confirm(
      `确定升级到「${plan.name}」套餐？将创建模拟支付订单，需在计费页确认到账。`,
      '升级确认',
      { type: 'warning', confirmButtonText: '确认升级', cancelButtonText: '取消' }
    )
  } catch {
    return
  }
  upgrading.value = plan.code
  try {
    const result = await saasUpgrade(plan.code)
    const payment = result?.payment
    ElMessage.success(
      payment
        ? `支付订单已创建（${formatMoney(payment.amount)}），请在计费与支付页确认到账`
        : '升级请求已提交'
    )
    loadSub()
    loadPlans()
  } catch (err) {
    ElMessage.error(`升级失败：${err.message}`)
  } finally {
    upgrading.value = ''
  }
}

async function cancelSubscription() {
  try {
    await ElMessageBox.confirm('确定取消订阅？当前周期仍可使用至周期结束。', '取消订阅', {
      type: 'warning', confirmButtonText: '确认取消', cancelButtonText: '再想想'
    })
  } catch {
    return
  }
  canceling.value = true
  try {
    await saasCancelSubscription()
    ElMessage.success('已开启到期取消')
    loadSub()
  } catch (err) {
    ElMessage.error(`取消失败：${err.message}`)
  } finally {
    canceling.value = false
  }
}

function refresh() {
  refreshing.value = true
  Promise.all([loadSub(), loadPlans()]).finally(() => { refreshing.value = false })
}
</script>

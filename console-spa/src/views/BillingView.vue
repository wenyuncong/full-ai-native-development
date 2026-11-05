<template>
  <div>
    <div class="page-head">
      <div>
        <h2>计费与支付</h2>
        <p>支付流水、发起支付与确认到账</p>
      </div>
      <el-button v-if="auth.isAdmin" type="primary" @click="openCreatePayment">
        <el-icon style="margin-right: 6px"><Plus /></el-icon>发起支付
      </el-button>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <section class="section-card">
      <div class="filter-bar">
        <el-select v-model="filters.status" placeholder="状态筛选" clearable style="width: 160px" @change="handleSearch">
          <el-option label="待处理" value="pending" />
          <el-option label="已确认" value="confirmed" />
          <el-option label="失败" value="failed" />
          <el-option label="已退款" value="refunded" />
        </el-select>
        <div class="spacer"></div>
        <el-button size="small" type="primary" @click="handleSearch">查询</el-button>
      </div>

      <div v-loading="loading">
        <el-table v-if="list.length" :data="list" stripe>
          <el-table-column label="支付 ID" min-width="140">
            <template #default="{ row }"><code class="mono">{{ shortId(row.id) }}</code></template>
          </el-table-column>
          <el-table-column label="金额" width="140">
            <template #default="{ row }"><strong>{{ formatMoney(row.amount, row.currency) }}</strong></template>
          </el-table-column>
          <el-table-column label="状态" width="120" align="center">
            <template #default="{ row }"><StatusTag :value="row.status" /></template>
          </el-table-column>
          <el-table-column label="渠道" width="110">
            <template #default="{ row }">{{ row.provider || '-' }}</template>
          </el-table-column>
          <el-table-column label="描述" min-width="200" show-overflow-tooltip>
            <template #default="{ row }">{{ row.description || '-' }}</template>
          </el-table-column>
          <el-table-column label="创建时间" width="168">
            <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
          </el-table-column>
          <el-table-column label="到账时间" width="168">
            <template #default="{ row }">{{ formatTime(row.paidAt) }}</template>
          </el-table-column>
          <el-table-column v-if="auth.isAdmin" label="操作" width="110" align="center">
            <template #default="{ row }">
              <el-button
                v-if="row.status === 'pending'"
                size="small"
                type="primary"
                link
                :loading="confirmingId === row.id"
                @click="confirmPayment(row)"
              >确认到账</el-button>
              <span v-else style="font-size: 12px; color: var(--slate-300)">-</span>
            </template>
          </el-table-column>
        </el-table>

        <div v-if="!loading && !list.length && !error" class="state-box">
          <el-icon :size="36" color="#cbd5e1"><Box /></el-icon>
          <span>暂无数据</span>
        </div>

        <el-alert v-if="error" :title="`加载失败：${error.message}`" type="error" :closable="false" show-icon>
          <template #default>
            <el-button size="small" type="primary" plain @click="paged.fetchData()" style="margin-top: 6px">
              <el-icon style="margin-right: 6px"><Refresh /></el-icon>重试
            </el-button>
          </template>
        </el-alert>
      </div>

      <div class="pagination-bar">
        <el-pagination
          layout="total, sizes, prev, pager, next"
          :total="total"
          :page-size="pageSize"
          :current-page="page"
          :page-sizes="[10, 20, 50, 100]"
          @current-change="paged.handlePageChange"
          @size-change="paged.handleSizeChange"
        />
      </div>
    </section>

    <!-- 发起支付 -->
    <el-dialog v-model="createVisible" title="发起支付" width="440px" :close-on-click-modal="false">
      <el-form ref="createFormRef" :model="createForm" :rules="createRules" label-position="top">
        <el-form-item label="金额（元）" prop="amountYuan">
          <el-input-number v-model="createForm.amountYuan" :min="0.01" :precision="2" :step="10" style="width: 100%" />
        </el-form-item>
        <el-form-item label="币种" prop="currency">
          <el-select v-model="createForm.currency" style="width: 100%">
            <el-option label="CNY 人民币" value="CNY" />
            <el-option label="USD 美元" value="USD" />
          </el-select>
        </el-form-item>
        <el-form-item label="描述" prop="description">
          <el-input v-model="createForm.description" placeholder="支付说明，如：升级套餐费用" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreate">发起</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '../stores/auth'
import { usePagedList } from '../composables/useAsyncState'
import StatusTag from '../components/StatusTag.vue'
import { formatTime, formatMoney } from '../utils/format'
import { saasPayments, saasCreatePayment, saasConfirmPayment, normalizeList } from '../api'

const auth = useAuthStore()
const filters = reactive({ status: '' })

const paged = usePagedList(async (params) => {
  const raw = await saasPayments({ page: params.page, pageSize: params.pageSize, status: params.status })
  return normalizeList(raw)
}, { pageSize: 20 })

const list = computed(() => paged.list.value)
const loading = computed(() => paged.loading.value)
const error = computed(() => paged.error.value)
const total = computed(() => paged.total.value)
const page = computed(() => paged.page.value)
const pageSize = computed(() => paged.size.value)

function handleSearch() {
  paged.search({ status: filters.status || '' })
}

function shortId(id) {
  if (!id) return '-'
  const s = String(id)
  return s.length > 10 ? `${s.slice(0, 8)}…` : s
}

const refreshing = ref(false)
function refresh() {
  refreshing.value = true
  paged.fetchData().finally(() => { refreshing.value = false })
}

// 发起支付
const createVisible = ref(false)
const createFormRef = ref()
const creating = ref(false)
const createForm = ref({ amountYuan: 100, currency: 'CNY', description: '' })
const createRules = {
  amountYuan: [{ required: true, message: '请输入金额', trigger: 'blur' }],
  currency: [{ required: true, message: '请选择币种', trigger: 'change' }]
}

function openCreatePayment() {
  createForm.value = { amountYuan: 100, currency: 'CNY', description: '' }
  createVisible.value = true
}

async function submitCreate() {
  await createFormRef.value.validate()
  creating.value = true
  try {
    const amountCents = Math.round(createForm.value.amountYuan * 100)
    await saasCreatePayment({
      amount: amountCents,
      currency: createForm.value.currency,
      description: createForm.value.description.trim()
    })
    ElMessage.success('支付请求已发起')
    createVisible.value = false
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`发起失败：${err.message}`)
  } finally {
    creating.value = false
  }
}

// 确认到账
const confirmingId = ref('')
async function confirmPayment(row) {
  confirmingId.value = row.id
  try {
    await saasConfirmPayment(row.id)
    ElMessage.success('支付已确认到账')
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`确认失败：${err.message}`)
  } finally {
    confirmingId.value = ''
  }
}
</script>

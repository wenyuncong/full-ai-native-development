<template>
  <div>
    <div class="page-head">
      <div>
        <h2>用户管理</h2>
        <p>租户内用户 CRUD、角色/启停/改密</p>
      </div>
      <el-button v-if="auth.isAdmin" type="primary" @click="openCreate">
        <el-icon style="margin-right: 6px"><Plus /></el-icon>新建用户
      </el-button>
      <el-button :loading="refreshing" @click="refresh">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>刷新
      </el-button>
    </div>

    <section class="section-card">
      <div class="filter-bar">
        <el-input v-model="filters.keyword" placeholder="搜索用户名" clearable @keyup.enter="handleSearch" @clear="handleSearch">
          <template #prefix><el-icon><Search /></el-icon></template>
        </el-input>
        <el-select v-model="filters.role" placeholder="角色筛选" clearable style="width: 150px" @change="handleSearch">
          <el-option label="管理员" value="admin" />
          <el-option label="操作员" value="operator" />
          <el-option label="只读用户" value="viewer" />
        </el-select>
        <div class="spacer"></div>
        <el-button size="small" type="primary" @click="handleSearch">查询</el-button>
      </div>

      <div v-loading="loading">
        <el-table v-if="list.length" :data="list" stripe>
          <el-table-column label="用户名" min-width="140">
            <template #default="{ row }"><strong>{{ row.username }}</strong></template>
          </el-table-column>
          <el-table-column label="角色" width="120" align="center">
            <template #default="{ row }">
              <el-select
                v-if="auth.isAdmin"
                :model-value="row.role"
                size="small"
                style="width: 110px"
                :disabled="busyUser === row.id"
                @change="(val) => changeRole(row, val)"
              >
                <el-option label="管理员" value="admin" />
                <el-option label="操作员" value="operator" />
                <el-option label="只读用户" value="viewer" />
              </el-select>
              <StatusTag v-else :value="row.role" :label="roleLabel(row.role)" />
            </template>
          </el-table-column>
          <el-table-column label="状态" width="110" align="center">
            <template #default="{ row }">
              <el-switch
                v-if="auth.isAdmin"
                :model-value="row.active"
                :disabled="busyUser === row.id"
                @change="(val) => toggleActive(row, val)"
              />
              <StatusTag v-else :value="row.active ? 'ok' : 'error'" :label="row.active ? '启用' : '禁用'" />
            </template>
          </el-table-column>
          <el-table-column label="创建时间" width="168">
            <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
          </el-table-column>
          <el-table-column label="最后登录" width="168">
            <template #default="{ row }">{{ formatTime(row.lastLoginAt) }}</template>
          </el-table-column>
          <el-table-column v-if="auth.isAdmin" label="操作" width="180" align="center">
            <template #default="{ row }">
              <el-button size="small" type="primary" link @click="openReset(row)">重置密码</el-button>
              <el-button size="small" type="danger" link @click="removeUser(row)">删除</el-button>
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

    <!-- 新建用户 -->
    <el-dialog v-model="createVisible" title="新建用户" width="440px" :close-on-click-modal="false">
      <el-form ref="createFormRef" :model="createForm" :rules="createRules" label-position="top">
        <el-form-item label="用户名" prop="username">
          <el-input v-model="createForm.username" autocomplete="off" />
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input v-model="createForm.password" type="password" show-password autocomplete="off" />
        </el-form-item>
        <el-form-item label="角色" prop="role">
          <el-select v-model="createForm.role" style="width: 100%">
            <el-option label="操作员" value="operator" />
            <el-option label="只读用户" value="viewer" />
            <el-option label="管理员" value="admin" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreate">创建</el-button>
      </template>
    </el-dialog>

    <!-- 重置密码 -->
    <el-dialog v-model="resetVisible" :title="`重置密码 · ${resetTarget?.username || ''}`" width="400px" :close-on-click-modal="false">
      <el-form ref="resetFormRef" :model="resetForm" :rules="resetRules" label-position="top">
        <el-form-item label="新密码" prop="newPassword">
          <el-input v-model="resetForm.newPassword" type="password" show-password autocomplete="off" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="resetVisible = false">取消</el-button>
        <el-button type="primary" :loading="resetting" @click="submitReset">确认重置</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAuthStore } from '../stores/auth'
import { usePagedList } from '../composables/useAsyncState'
import StatusTag from '../components/StatusTag.vue'
import { formatTime, roleLabel } from '../utils/format'
import { saasUsers, saasCreateUser, saasUpdateUser, saasDeleteUser, normalizeList } from '../api'

const auth = useAuthStore()

const filters = reactive({ keyword: '', role: '' })

const paged = usePagedList(async (params) => {
  const raw = await saasUsers({ page: params.page, pageSize: params.pageSize, keyword: params.keyword, role: params.role })
  return normalizeList(raw)
}, { pageSize: 20 })

const list = computed(() => paged.list.value)
const loading = computed(() => paged.loading.value)
const error = computed(() => paged.error.value)
const total = computed(() => paged.total.value)
const page = computed(() => paged.page.value)
const pageSize = computed(() => paged.size.value)

function handleSearch() {
  paged.search({ keyword: filters.keyword.trim(), role: filters.role || '' })
}

const refreshing = ref(false)
function refresh() {
  refreshing.value = true
  paged.fetchData().finally(() => { refreshing.value = false })
}

// 新建
const createVisible = ref(false)
const createFormRef = ref()
const creating = ref(false)
const createForm = ref({ username: '', password: '', role: 'operator' })
const createRules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    { min: 6, message: '密码至少 6 位', trigger: 'blur' }
  ],
  role: [{ required: true, message: '请选择角色', trigger: 'change' }]
}

function openCreate() {
  createForm.value = { username: '', password: '', role: 'operator' }
  createVisible.value = true
}

async function submitCreate() {
  await createFormRef.value.validate()
  creating.value = true
  try {
    await saasCreateUser({ username: createForm.value.username.trim(), password: createForm.value.password, role: createForm.value.role })
    ElMessage.success('用户创建成功')
    createVisible.value = false
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`创建失败：${err.message}`)
  } finally {
    creating.value = false
  }
}

// 角色 / 启停
const busyUser = ref(null)

async function changeRole(row, role) {
  busyUser.value = row.id
  try {
    await saasUpdateUser(row.id, { role })
    ElMessage.success('角色已更新')
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`更新失败：${err.message}`)
    paged.fetchData()
  } finally {
    busyUser.value = null
  }
}

async function toggleActive(row, active) {
  busyUser.value = row.id
  try {
    await saasUpdateUser(row.id, { active })
    ElMessage.success(active ? '已启用' : '已禁用')
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`操作失败：${err.message}`)
    paged.fetchData()
  } finally {
    busyUser.value = null
  }
}

// 重置密码
const resetVisible = ref(false)
const resetFormRef = ref()
const resetTarget = ref(null)
const resetting = ref(false)
const resetForm = ref({ newPassword: '' })
const resetRules = {
  newPassword: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 6, message: '密码至少 6 位', trigger: 'blur' }
  ]
}

function openReset(row) {
  resetTarget.value = row
  resetForm.value = { newPassword: '' }
  resetVisible.value = true
}

async function submitReset() {
  await resetFormRef.value.validate()
  resetting.value = true
  try {
    await saasUpdateUser(resetTarget.value.id, { password: resetForm.value.newPassword })
    ElMessage.success('密码已重置')
    resetVisible.value = false
  } catch (err) {
    ElMessage.error(`重置失败：${err.message}`)
  } finally {
    resetting.value = false
  }
}

// 删除
async function removeUser(row) {
  try {
    await ElMessageBox.confirm(`确定删除用户「${row.username}」？该操作不可撤销。`, '删除确认', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消'
    })
  } catch {
    return
  }
  try {
    await saasDeleteUser(row.id)
    ElMessage.success('用户已删除')
    paged.fetchData()
  } catch (err) {
    ElMessage.error(`删除失败：${err.message}`)
  }
}
</script>

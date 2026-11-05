// 核心治理路由（Open Core 永久开源部分）：登录 + AppLayout 下的治理视图
import { useAuthStore } from '../stores/auth'

// 核心 AppLayout 子路由（不含商业 SaaS 视图）
export const coreAppChildren = [
  { path: 'overview', name: 'overview', component: () => import('../views/DashboardView.vue'), meta: { title: '总览' } },
  { path: 'missions', name: 'missions', component: () => import('../views/MissionsView.vue'), meta: { title: '任务' } },
  { path: 'scheduler', name: 'scheduler', component: () => import('../views/SchedulerView.vue'), meta: { title: '调度' } },
  { path: 'approvals', name: 'approvals', component: () => import('../views/ApprovalsView.vue'), meta: { title: '审批' } },
  { path: 'audit', name: 'audit', component: () => import('../views/AuditView.vue'), meta: { title: '审计链' } },
  { path: 'taskpack', name: 'taskpack', component: () => import('../views/TaskPackView.vue'), meta: { title: '任务包' } },
  { path: 'domain-map', name: 'domain-map', component: () => import('../views/DomainMapView.vue'), meta: { title: '领域地图' } },
  { path: 'scorecards', name: 'scorecards', component: () => import('../views/ScorecardsView.vue'), meta: { title: '评分卡' } },
  { path: 'hosts', name: 'hosts', component: () => import('../views/HostsView.vue'), meta: { title: 'Host' } },
  { path: 'assets', name: 'assets', component: () => import('../views/AssetsView.vue'), meta: { title: '资产来源' } }
]

// 核心路由表（不含商业路由；商业路由由 routes.commercial.js 在 full 版追加）
export const coreRoutes = [
  {
    path: '/login',
    name: 'login',
    component: () => import('../views/LoginView.vue'),
    meta: { title: '登录', public: true }
  },
  {
    path: '/',
    component: () => import('../layouts/AppLayout.vue'),
    redirect: '/overview',
    children: coreAppChildren
  },
  { path: '/:pathMatch(.*)*', redirect: '/overview' }
]

// 核心守卫（租户端基础鉴权 + saasOnly/adminOnly）
export function coreGuard(to) {
  const auth = useAuthStore()
  if (to.meta.public) return true
  if (!auth.isLoggedIn) return { name: 'login' }
  if (to.meta.saasOnly && !auth.isSaaS) return { name: 'overview' }
  if (to.meta.adminOnly && !auth.isAdmin) return { name: 'overview' }
  return true
}

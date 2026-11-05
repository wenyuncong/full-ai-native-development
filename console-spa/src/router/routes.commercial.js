// 商业路由（Proprietary）：平台超管分区 + 多租户 SaaS 商业视图
// full 版由 router/index.js 动态引入；oss 版物理排除本文件，Vite 死代码剔除
import { usePlatformAuthStore } from '../stores/platformAuth'

// AppLayout 下的 SaaS 商业子路由（多租户管理）
export const commercialAppChildren = [
  { path: 'tenants', name: 'tenants', component: () => import('../views/TenantsView.vue'), meta: { title: '租户管理', saasOnly: true, adminOnly: true } },
  { path: 'users', name: 'users', component: () => import('../views/UsersView.vue'), meta: { title: '用户管理', saasOnly: true, adminOnly: true } },
  { path: 'subscription', name: 'subscription', component: () => import('../views/SubscriptionView.vue'), meta: { title: '订阅管理', saasOnly: true } },
  { path: 'billing', name: 'billing', component: () => import('../views/BillingView.vue'), meta: { title: '计费与支付', saasOnly: true } },
  { path: 'quota', name: 'quota', component: () => import('../views/QuotaView.vue'), meta: { title: '用量与配额', saasOnly: true, adminOnly: true } }
]

// 平台超管分区路由（#/platform/*）
export const commercialPlatformRoutes = [
  {
    path: '/platform/login',
    name: 'platform-login',
    component: () => import('../views/platform/PlatformLoginView.vue'),
    meta: { title: '平台登录', public: true, platform: true }
  },
  {
    path: '/platform',
    component: () => import('../layouts/PlatformLayout.vue'),
    redirect: '/platform/dashboard',
    meta: { platform: true },
    children: [
      { path: 'dashboard', name: 'platform-dashboard', component: () => import('../views/platform/PlatformDashboard.vue'), meta: { title: '运营看板', platform: true } },
      { path: 'tenants', name: 'platform-tenants', component: () => import('../views/platform/PlatformTenantsView.vue'), meta: { title: '租户治理', platform: true } },
      { path: 'plans', name: 'platform-plans', component: () => import('../views/platform/PlatformPlansView.vue'), meta: { title: '套餐管理', platform: true } },
      { path: 'payments', name: 'platform-payments', component: () => import('../views/platform/PlatformPaymentsView.vue'), meta: { title: '支付监管', platform: true } },
      { path: 'audit', name: 'platform-audit', component: () => import('../views/platform/PlatformAuditView.vue'), meta: { title: '平台审计', platform: true } }
    ]
  }
]

// 商业路由表（平台分区独立 + SaaS 子路由挂到 AppLayout）
export const commercialRoutes = [
  ...commercialPlatformRoutes
  // commercialAppChildren 由 router/index.js 合并进 AppLayout children
]

// 商业守卫：平台分区独立会话校验
export function commercialGuard(to) {
  const platformAuth = usePlatformAuthStore()
  if (to.matched.some((r) => r.meta.platform)) {
    if (to.meta.public) {
      if (platformAuth.isLoggedIn) return { name: 'platform-dashboard' }
      return true
    }
    if (!platformAuth.isLoggedIn) {
      return { name: 'platform-login' }
    }
    return true
  }
  // 非平台路由：放行给 coreGuard 继续
  return undefined
}

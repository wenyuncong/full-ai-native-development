// 路由装配入口：按 VITE_EDITION 静态装配 core / commercial 路由表
// - full（默认）：核心治理 + 商业（平台超管分区 + 多租户 SaaS 视图）
// - oss：仅核心治理；商业模块通过 vite resolve.alias 替换为空 stub
import { createRouter, createWebHashHistory } from 'vue-router'
import { coreRoutes, coreAppChildren, coreGuard } from './routes.core.js'
import { commercialRoutes, commercialAppChildren, commercialGuard } from './routes.commercial.js'

// 合并：商业 SaaS 子路由挂到 AppLayout（oss 版 commercialAppChildren 为空数组）
const appLayout = coreRoutes.find((r) => r.path === '/')
if (appLayout && commercialAppChildren?.length) {
  appLayout.children = [...coreAppChildren, ...commercialAppChildren]
}

const routes = [
  ...coreRoutes,
  ...(commercialRoutes || [])
]

const router = createRouter({
  history: createWebHashHistory(),
  routes
})

router.beforeEach((to) => {
  // 商业守卫优先（平台分区独立会话）；oss 版 commercialGuard 为 noop
  const commercialResult = commercialGuard ? commercialGuard(to) : undefined
  if (commercialResult) return commercialResult
  return coreGuard(to)
})

router.afterEach((to) => {
  document.title = to.meta.title ? `${to.meta.title} · AI 开发治理控制台` : 'AI 开发治理控制台'
})

export default router

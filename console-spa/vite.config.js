import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = fileURLToPath(new URL('.', import.meta.url))

// base 使用相对路径 './'：适配 Go embed 挂载（AI_KERNEL_UI=spa 时挂载于 / 与 /console-spa/）
// 构建产物输出至 dist/（会覆盖现有占位 index.html，属预期行为）
// 代理目标可用 VITE_PROXY_TARGET 环境变量覆盖（截图验收：local=8088 / saas=8089 双网关）
const proxyTarget = process.env.VITE_PROXY_TARGET || 'http://127.0.0.1:8088'
// Open Core 版本开关：full（默认，含商业路由）/ oss（仅核心治理，商业模块死代码剔除）
// 显式 define 确保 rollup 编译期静态判定，oss 构建时 commercial 动态 import 分支被剔除
const edition = process.env.VITE_EDITION || 'full'
export default defineConfig({
  base: './',
  plugins: [vue()],
  define: {
    'import.meta.env.VITE_EDITION': JSON.stringify(edition)
  },
  resolve: {
    // oss 构建：把商业路由模块别名到空 stub，物理删除商业文件后 build 仍成功
    alias: edition === 'oss'
      ? [{ find: './routes.commercial.js', replacement: resolve(__dirname, 'src/router/routes.commercial.oss.js') }]
      : []
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    chunkSizeWarningLimit: 1600,
    target: 'esnext',
    rollupOptions: {
      output: {
        // Go embed 默认不嵌入 . / _ 开头文件，vite 的 _plugin-vue_export-helper chunk
        // 会导致 embed 后 404、动态 import 链断裂白屏——这里统一重命名规避下划线前缀
        chunkFileNames: (chunkInfo) => {
          const nm = String(chunkInfo.name || 'chunk')
          const safe = nm.startsWith('_') ? 'hlp-' + nm.slice(1) : nm
          return `assets/${safe}-[hash].js`
        },
        entryFileNames: 'assets/[name]-[hash].js',
        assetFileNames: (assetInfo) => {
          const nm = String(assetInfo.names?.[0] || assetInfo.name || 'asset')
          const safe = nm.startsWith('_') ? 'hlp-' + nm.slice(1) : nm
          return `assets/${safe.replace(/\.[^.]+$/, '')}-[hash].[ext]`
        }
      }
    }
  },
  server: {
    port: 5173,
    host: '127.0.0.1',
    proxy: {
      '/v1': {
        target: proxyTarget,
        changeOrigin: true
      },
      '/healthz': {
        target: proxyTarget,
        changeOrigin: true
      }
    }
  }
})

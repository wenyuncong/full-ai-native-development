<template>
  <div class="async-panel">
    <!-- loading -->
    <div v-if="state === 'loading'" class="state-box" v-loading="true" style="min-height: 160px">
      <span style="font-size: 13px; color: var(--slate-400)">加载中…</span>
    </div>

    <!-- empty -->
    <div v-else-if="state === 'empty'" class="state-box">
      <el-icon :size="36" color="#cbd5e1"><Box /></el-icon>
      <span>{{ emptyText || '暂无数据' }}</span>
    </div>

    <!-- error -->
    <div v-else-if="state === 'error'" class="state-box">
      <el-icon :size="36" color="#fca5a5"><CircleCloseFilled /></el-icon>
      <span style="color: var(--danger); max-width: 90%; text-align: center">{{ errorText }}</span>
      <el-button class="retry-btn" type="primary" plain size="small" @click="onRetry">
        <el-icon style="margin-right: 6px"><Refresh /></el-icon>重试
      </el-button>
    </div>

    <!-- success -->
    <slot v-else />
  </div>
</template>

<script setup>
defineProps({
  state: { type: String, default: 'loading' },
  emptyText: { type: String, default: '暂无数据' },
  errorText: { type: String, default: '加载失败' }
})
const emit = defineEmits(['retry'])
function onRetry() {
  emit('retry')
}
</script>

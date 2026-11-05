<template>
  <div class="kpi-card">
    <span class="kpi-icon" :class="tone"><el-icon :size="20"><component :is="icon" /></el-icon></span>
    <div style="min-width: 0">
      <div class="kpi-value" :style="{ color: valueColor || undefined }">{{ value }}</div>
      <div class="kpi-label">{{ label }}</div>
    </div>
  </div>
</template>

<script setup>
defineProps({
  label: { type: String, required: true },
  value: { type: [String, Number], default: '-' },
  icon: { type: String, default: 'DataLine' },
  tone: { type: String, default: 'teal' },
  valueColor: { type: String, default: '' }
})
</script>

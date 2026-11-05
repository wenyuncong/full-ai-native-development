<template>
  <el-tag :type="type" size="small" effect="light" round>
    <span class="status-tag">
      <span class="dot"></span>{{ label }}
    </span>
  </el-tag>
</template>

<script setup>
import { computed } from 'vue'
import { tagType, statusLabel } from '../utils/format'

const props = defineProps({
  value: { type: [String, Number], default: '' },
  label: { type: String, default: '' }
})
const type = computed(() => tagType(props.value))
const label = computed(() => props.label || statusLabel(props.value))
</script>

<template>
  <n-alert :type="alertType" :title="resolvedTitle" :show-icon="true" class="doc-tip">
    <slot />
  </n-alert>
</template>

<script setup>
import { computed } from 'vue'
import { NAlert } from 'naive-ui'

const props = defineProps({
  type: { type: String, default: 'info' },
  title: { type: String, default: '' },
})

const TYPE_MAP = {
  info: 'info',
  tip: 'success',
  success: 'success',
  warning: 'warning',
  danger: 'error',
  error: 'error',
}

const DEFAULT_TITLES = {
  info: '说明',
  tip: '提示',
  success: '提示',
  warning: '注意',
  danger: '警告',
  error: '警告',
}

const alertType = computed(() => TYPE_MAP[props.type?.toLowerCase()] || 'info')
const resolvedTitle = computed(() => props.title || DEFAULT_TITLES[props.type?.toLowerCase()] || '')
</script>

<style scoped>
.doc-tip {
  margin: 12px 0 14px;
}

.doc-tip :deep(.n-alert-body__content > :first-child) {
  margin-top: 0;
}

.doc-tip :deep(.n-alert-body__content > :last-child) {
  margin-bottom: 0;
}
</style>

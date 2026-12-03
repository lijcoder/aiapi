<template>
  <div class="doc-api-bar">
    <span class="doc-method" :class="`doc-method-${methodLower}`">{{ methodUpper }}</span>
    <code class="doc-api-path">
      <template v-for="(seg, idx) in pathSegments" :key="idx">
        <span v-if="seg.isParam" class="doc-path-param">{{ seg.text }}</span>
        <template v-else>{{ seg.text }}</template>
      </template>
    </code>
    <n-button size="tiny" secondary class="doc-copy-path-btn" @click="copyPath">
      <template #icon>
        <n-icon :size="13"><CopyOutline /></n-icon>
      </template>
      复制路径
    </n-button>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { NButton, NIcon, useMessage } from 'naive-ui'
import { CopyOutline } from '@vicons/ionicons5'
import { copyText } from '../../utils'

const props = defineProps({
  method: { type: String, default: 'POST' },
  path: { type: String, required: true },
})

const message = useMessage()

const methodUpper = computed(() => String(props.method || 'POST').toUpperCase())
const methodLower = computed(() => methodUpper.value.toLowerCase())

// 将路径拆分为普通段与变量段（:provider、:format、{taskId}）以便高亮展示
const pathSegments = computed(() => {
  const raw = String(props.path || '')
  const parts = raw.split(/(:[a-zA-Z_][a-zA-Z0-9_-]*|\{[a-zA-Z_][a-zA-Z0-9_-]*\})/g)
  return parts.filter(Boolean).map((text) => ({
    text,
    isParam: /^(:[a-zA-Z_][a-zA-Z0-9_-]*|\{[a-zA-Z_][a-zA-Z0-9_-]*\})$/.test(text),
  }))
})

async function copyPath() {
  const ok = await copyText(props.path)
  if (ok) {
    message.success('接口路径已复制')
  } else {
    message.warning('复制失败，请手动选中复制')
  }
}
</script>

<style scoped>
.doc-api-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 12px 0 14px;
  padding: 9px 12px;
  border: 1px solid #e6eaf0;
  border-radius: 8px;
  background: #f8fafc;
}

.doc-method {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 52px;
  padding: 2px 8px;
  border-radius: 4px;
  font-family: 'SF Mono', 'Fira Code', Menlo, Consolas, monospace;
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.4px;
  flex-shrink: 0;
}

.doc-method-get {
  color: #137333;
  background: #e6f4ea;
}

.doc-method-post {
  color: #1769aa;
  background: #e8f2fd;
}

.doc-method-put,
.doc-method-patch {
  color: #b26a00;
  background: #fef3e0;
}

.doc-method-delete {
  color: #c62828;
  background: #fdecea;
}

.doc-method-any,
.doc-method-head,
.doc-method-options {
  color: #555;
  background: #eceef2;
}

.doc-api-path {
  flex: 1;
  min-width: 0;
  padding: 0;
  background: transparent;
  font-family: 'SF Mono', 'Fira Code', Menlo, Consolas, monospace;
  font-size: 13.5px;
  font-weight: 600;
  color: #1f2329;
  overflow-x: auto;
  white-space: nowrap;
}

.doc-path-param {
  color: #18a058;
  background: rgba(24, 160, 88, 0.1);
  padding: 1px 4px;
  border-radius: 3px;
}

.doc-copy-path-btn {
  flex-shrink: 0;
}

@media (max-width: 680px) {
  .doc-api-bar {
    flex-wrap: wrap;
  }
}
</style>

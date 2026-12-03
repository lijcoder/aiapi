<template>
  <div class="doc-code-block">
    <div class="doc-code-toolbar">
      <span class="doc-code-lang">{{ lang }}</span>
      <button type="button" class="doc-copy-btn" @click="copyCode">
        <n-icon :size="13"><CopyOutline /></n-icon>
        <span>复制</span>
      </button>
    </div>
    <pre class="doc-code-pre"><code>{{ code }}</code></pre>
  </div>
</template>

<script setup>
import { NIcon, useMessage } from 'naive-ui'
import { CopyOutline } from '@vicons/ionicons5'
import { copyText } from '../../utils'

const props = defineProps({
  lang: { type: String, default: 'code' },
  code: { type: String, default: '' },
})

const message = useMessage()

async function copyCode() {
  const ok = await copyText(props.code)
  if (ok) {
    message.success('示例已复制')
  } else {
    message.warning('复制失败，请手动选中复制')
  }
}
</script>

<style scoped>
.doc-code-block {
  margin: 12px 0 16px;
  border-radius: 8px;
  overflow: hidden;
  background: #f6f8fa;
  border: 1px solid #e5e7eb;
}

.doc-code-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 12px;
  background: #eff2f5;
  border-bottom: 1px solid #e5e7eb;
}

.doc-code-lang {
  font-size: 12px;
  color: #6b7280;
  font-family: 'SF Mono', 'Fira Code', Menlo, Consolas, monospace;
}

.doc-copy-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: none;
  background: transparent;
  color: #4b5563;
  font-size: 12px;
  padding: 3px 8px;
  border-radius: 4px;
  cursor: pointer;
  transition: color 0.15s, background 0.15s;
}

.doc-copy-btn:hover {
  color: #18a058;
  background: rgba(24, 160, 88, 0.08);
}

.doc-code-pre {
  margin: 0;
  padding: 14px 16px;
  overflow-x: auto;
  font-family: 'SF Mono', 'Fira Code', Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.65;
  color: #24292f;
  background: transparent;
}

.doc-code-pre code {
  display: block;
  padding: 0;
  background: transparent;
  color: inherit;
  font-size: inherit;
}
</style>

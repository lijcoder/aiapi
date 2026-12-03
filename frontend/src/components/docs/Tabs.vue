<template>
  <div class="doc-tabs-box">
    <n-tabs type="line" size="small" animated>
      <n-tab-pane
        v-for="(tab, idx) in tabNodes"
        :key="tab.key || idx"
        :name="`tab-${idx}`"
        :tab="tab.props?.title || tab.props?.label || `选项 ${idx + 1}`"
      >
        <div class="doc-tab-body">
          <DocRenderer :nodes="tab.children || []" />
        </div>
      </n-tab-pane>
    </n-tabs>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { NTabs, NTabPane } from 'naive-ui'
import DocRenderer from './DocRenderer.vue'

const props = defineProps({
  childNodes: { type: Array, default: () => [] },
})

const tabNodes = computed(() =>
  (props.childNodes || []).filter((n) => n.type === 'component' && n.name === 'Tab')
)
</script>

<style scoped>
.doc-tabs-box {
  margin: 14px 0 20px;
  padding: 6px 18px 16px;
  border: 1px solid #e6eaf0;
  border-radius: 8px;
  background: #fff;
}

.doc-tab-body {
  padding-top: 4px;
}

.doc-tab-body > :first-child {
  margin-top: 0;
}

.doc-tab-body > :last-child {
  margin-bottom: 0;
}
</style>

<template>
  <template v-for="node in nodes" :key="node.key">
    <!-- 普通 Markdown HTML 块 -->
    <div v-if="node.type === 'html'" class="md-chunk" v-html="node.html" />

    <!-- Tabs 需要接收子 Tab 节点结构以渲染 Naive UI n-tab-pane -->
    <DocTabs
      v-else-if="node.type === 'component' && node.name === 'Tabs'"
      v-bind="node.props"
      :child-nodes="node.children"
    />

    <!-- 已注册的通用文档组件（如 ApiCall / Tip / CodeBlock，后续扩展只需往 registry 加一行） -->
    <component
      :is="registry[node.name]"
      v-else-if="node.type === 'component' && registry[node.name]"
      v-bind="node.props"
    >
      <DocRenderer v-if="node.children?.length" :nodes="node.children" />
    </component>

    <!-- 未注册的组件名：直接透出其内部 Markdown，避免误删内容 -->
    <DocRenderer v-else-if="node.children?.length" :nodes="node.children" />
  </template>
</template>

<script setup>
import ApiCall from './ApiCall.vue'
import CodeBlock from './CodeBlock.vue'
import Tip from './Tip.vue'
import DocTabs from './Tabs.vue'

defineOptions({ name: 'DocRenderer' })

defineProps({
  nodes: { type: Array, default: () => [] },
})

// 文档可用组件注册表：新增可视化组件只需在此处注册，即可在 .md 中直接以 <ComponentName ... /> 使用
const registry = {
  ApiCall,
  CodeBlock,
  Tip,
}
</script>

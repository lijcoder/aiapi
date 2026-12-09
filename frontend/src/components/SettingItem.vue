<template>
  <div class="setting-item">
    <div class="setting-item-head">
      <div class="setting-item-main">
        <div class="setting-item-title">
          <span class="setting-item-name">{{ item.name || item.key }}</span>
          <n-tag size="tiny" :bordered="false">{{ item.key }}</n-tag>
          <n-tag size="tiny" type="info" :bordered="false">{{ item.value_type }}</n-tag>
        </div>
        <div class="setting-item-desc">{{ item.description || '无说明' }}</div>
        <div class="setting-item-updated">最近更新：{{ formatTime(item.updated_at) }}</div>
      </div>

      <!-- bool 类型：直接开关切换 -->
      <div v-if="item.value_type === 'bool'" class="setting-item-control">
        <n-switch
          :value="item.value === 'true'"
          :loading="saving"
          @update:value="(val) => emit('save', val ? 'true' : 'false')"
        >
          <template #checked>开启</template>
          <template #unchecked>关闭</template>
        </n-switch>
      </div>

      <!-- json 类型且配置了候选值：多选下拉 + 保存 -->
      <div v-else-if="optionMode" class="setting-item-control setting-item-control-wide">
        <n-select
          v-model:value="selected"
          multiple
          :options="item.options"
          placeholder="请选择"
          style="flex:1"
        />
        <n-button
          type="primary"
          size="small"
          :loading="saving"
          :disabled="!dirty"
          @click="emit('save', JSON.stringify(selected))"
        >
          保存
        </n-button>
      </div>

      <!-- json 类型：多行文本 + 保存 -->
      <div v-else-if="item.value_type === 'json'" class="setting-item-control setting-item-control-wide setting-item-control-column">
        <n-input
          v-model:value="draft"
          type="textarea"
          :autosize="{ minRows: 2, maxRows: 6 }"
          placeholder="请输入合法 JSON"
        />
        <div class="setting-item-actions">
          <n-button
            type="primary"
            size="small"
            :loading="saving"
            :disabled="!dirty"
            @click="emit('save', draft ?? '')"
          >
            保存
          </n-button>
        </div>
      </div>

      <!-- 其它文本 / 整数类型：单行输入 + 保存 -->
      <div v-else class="setting-item-control setting-item-control-wide">
        <n-input
          v-model:value="draft"
          size="small"
          :placeholder="item.value_type === 'int' ? '请输入整数' : '请输入配置值'"
        />
        <n-button
          type="primary"
          size="small"
          :loading="saving"
          :disabled="!dirty"
          @click="emit('save', draft ?? '')"
        >
          保存
        </n-button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { NButton, NInput, NSelect, NSwitch, NTag } from 'naive-ui'
import { formatTime } from '../utils'

const props = defineProps({
  item: { type: Object, required: true },
  saving: { type: Boolean, default: false },
})
const emit = defineEmits(['save'])

const draft = ref(props.item.value)
const selected = ref(parseStringArray(props.item.value))
watch(
  () => props.item.value,
  (val) => {
    draft.value = val
    selected.value = parseStringArray(val)
  }
)

const optionMode = computed(
  () => props.item.value_type === 'json' && Array.isArray(props.item.options) && props.item.options.length > 0
)

const dirty = computed(() => {
  if (optionMode.value) {
    return JSON.stringify(selected.value) !== JSON.stringify(parseStringArray(props.item.value))
  }
  return (draft.value ?? '') !== (props.item.value ?? '')
})

function parseStringArray(raw) {
  try {
    const arr = JSON.parse(raw || '[]')
    return Array.isArray(arr) ? arr.map(String) : []
  } catch {
    return []
  }
}
</script>

<style scoped>
.setting-item {
  border: 1px solid #efeff5;
  border-radius: 6px;
  padding: 14px 16px;
  background: #fff;
}
.setting-item-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}
.setting-item-main {
  flex: 1;
  min-width: 240px;
}
.setting-item-title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
  flex-wrap: wrap;
}
.setting-item-name {
  font-weight: 600;
  font-size: 14px;
  color: #222;
}
.setting-item-desc {
  font-size: 13px;
  color: #666;
  line-height: 1.5;
}
.setting-item-updated {
  font-size: 12px;
  color: #999;
  margin-top: 6px;
}
.setting-item-control {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-top: 4px;
}
.setting-item-control-wide {
  min-width: 340px;
  flex: 1;
  max-width: 460px;
}
.setting-item-control-column {
  flex-direction: column;
  align-items: stretch;
}
.setting-item-actions {
  display: flex;
  justify-content: flex-end;
}
</style>

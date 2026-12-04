<template>
  <div style="display:flex;flex-direction:column;gap:16px;max-width:920px">
    <n-card title="系统设置" size="small">
      <template #header-extra>
        <n-button size="small" :loading="loading" @click="loadSettings">刷新</n-button>
      </template>

      <n-alert type="info" :bordered="false" style="margin-bottom:16px">
        代理链路所需的系统配置由后台定时任务每 1 分钟按需同步到本地内存缓存（同步范围由 <code>cache_sync_keys</code> 决定），保存后将在下次定时刷新时生效。
      </n-alert>

      <n-spin :show="loading">
        <div v-if="!loading && settings.length === 0" style="padding:32px;text-align:center;color:#999">
          暂无系统配置项
        </div>

        <div v-else style="display:flex;flex-direction:column;gap:14px">
          <div
            v-for="item in settings"
            :key="item.key"
            style="border:1px solid #efeff5;border-radius:6px;padding:14px 16px;background:#fff"
          >
            <div style="display:flex;align-items:flex-start;justify-content:space-between;gap:16px;flex-wrap:wrap">
              <div style="flex:1;min-width:240px">
                <div style="display:flex;align-items:center;gap:8px;margin-bottom:4px">
                  <span style="font-weight:600;font-size:14px;color:#222">{{ settingLabel(item.key) }}</span>
                  <n-tag size="tiny" :bordered="false">{{ item.key }}</n-tag>
                  <n-tag size="tiny" type="info" :bordered="false">{{ item.value_type }}</n-tag>
                </div>
                <div style="font-size:13px;color:#666;line-height:1.5">
                  {{ item.description || '无说明' }}
                </div>
                <div style="font-size:12px;color:#999;margin-top:6px">
                  最近更新：{{ formatTime(item.updated_at) }}
                </div>
              </div>

              <!-- bool 类型：直接开关切换 -->
              <div v-if="item.value_type === 'bool'" style="display:flex;align-items:center;gap:10px;padding-top:4px">
                <n-switch
                  :value="item.value === 'true'"
                  :loading="!!saving[item.key]"
                  @update:value="(val) => saveBool(item, val)"
                >
                  <template #checked>开启</template>
                  <template #unchecked>关闭</template>
                </n-switch>
              </div>

              <!-- cache_sync_keys：多选下拉框 -->
              <div v-else-if="item.key === 'cache_sync_keys'" style="display:flex;align-items:center;gap:8px;min-width:340px;flex:1;max-width:460px">
                <n-select
                  v-model:value="drafts[item.key]"
                  multiple
                  clearable
                  filterable
                  tag
                  placeholder="选择需要同步到本地缓存的配置 Key"
                  :options="syncKeyOptions"
                  style="flex:1"
                />
                <n-button
                  type="primary"
                  size="small"
                  :loading="!!saving[item.key]"
                  :disabled="!isDirty(item)"
                  @click="saveSyncKeys(item)"
                >
                  保存
                </n-button>
              </div>

              <!-- json / 其它文本类型 -->
              <div v-else-if="item.value_type === 'json'" style="display:flex;flex-direction:column;gap:8px;min-width:340px;flex:1;max-width:460px">
                <n-input
                  v-model:value="drafts[item.key]"
                  type="textarea"
                  :autosize="{ minRows: 2, maxRows: 6 }"
                  placeholder="请输入合法 JSON"
                />
                <div style="display:flex;justify-content:flex-end">
                  <n-button
                    type="primary"
                    size="small"
                    :loading="!!saving[item.key]"
                    :disabled="!isDirty(item)"
                    @click="saveText(item)"
                  >
                    保存
                  </n-button>
                </div>
              </div>

              <div v-else style="display:flex;align-items:center;gap:8px;min-width:280px;flex:1;max-width:420px">
                <n-input
                  v-model:value="drafts[item.key]"
                  size="small"
                  :placeholder="item.value_type === 'int' ? '请输入整数' : '请输入配置值'"
                />
                <n-button
                  type="primary"
                  size="small"
                  :loading="!!saving[item.key]"
                  :disabled="!isDirty(item)"
                  @click="saveText(item)"
                >
                  保存
                </n-button>
              </div>
            </div>
          </div>
        </div>
      </n-spin>
    </n-card>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import { NCard, NButton, NAlert, NSpin, NTag, NSwitch, NSelect, NInput, useMessage } from 'naive-ui'
import { listSystemSettings, updateSystemSetting } from '../../api'
import { formatTime } from '../../utils'

const message = useMessage()
const loading = ref(false)
const settings = ref([])
const drafts = reactive({})
const saving = reactive({})

const labelMap = {
  request_log_enabled: '代理请求日志记录',
  cache_sync_keys: '本地缓存按需同步项',
}

function settingLabel(key) {
  return labelMap[key] || key
}

const syncKeyOptions = computed(() =>
  settings.value
    .filter((s) => s.key !== 'cache_sync_keys')
    .map((s) => ({
      label: `${settingLabel(s.key)} (${s.key})`,
      value: s.key,
    }))
)

function parseStringArray(raw) {
  try {
    const arr = JSON.parse(raw || '[]')
    return Array.isArray(arr) ? arr.map(String) : []
  } catch {
    return []
  }
}

function initDraft(item) {
  if (item.key === 'cache_sync_keys') {
    drafts[item.key] = parseStringArray(item.value)
  } else {
    drafts[item.key] = item.value
  }
}

function isDirty(item) {
  if (item.key === 'cache_sync_keys') {
    const curr = JSON.stringify(drafts[item.key] || [])
    const orig = JSON.stringify(parseStringArray(item.value))
    return curr !== orig
  }
  return (drafts[item.key] ?? '') !== item.value
}

async function loadSettings() {
  loading.value = true
  try {
    const data = await listSystemSettings()
    settings.value = data || []
    for (const item of settings.value) {
      initDraft(item)
    }
  } catch (e) {
    message.error(e.msg || '加载系统配置失败')
  } finally {
    loading.value = false
  }
}

function applyUpdated(updated) {
  const idx = settings.value.findIndex((s) => s.key === updated.key)
  if (idx >= 0) {
    settings.value[idx] = updated
  }
  initDraft(updated)
}

async function saveBool(item, val) {
  saving[item.key] = true
  try {
    const updated = await updateSystemSetting(item.key, val ? 'true' : 'false')
    applyUpdated(updated)
    message.success('配置已保存，将在下次定时刷新后生效')
  } catch (e) {
    message.error(e.msg || '保存配置失败')
  } finally {
    saving[item.key] = false
  }
}

async function saveSyncKeys(item) {
  saving[item.key] = true
  try {
    const raw = JSON.stringify(drafts[item.key] || [])
    const updated = await updateSystemSetting(item.key, raw)
    applyUpdated(updated)
    message.success('同步列表已保存，将在下次定时刷新后生效')
  } catch (e) {
    message.error(e.msg || '保存配置失败')
  } finally {
    saving[item.key] = false
  }
}

async function saveText(item) {
  saving[item.key] = true
  try {
    const updated = await updateSystemSetting(item.key, drafts[item.key] ?? '')
    applyUpdated(updated)
    message.success('配置已保存，将在下次定时刷新后生效')
  } catch (e) {
    message.error(e.msg || '保存配置失败')
  } finally {
    saving[item.key] = false
  }
}

onMounted(() => {
  loadSettings()
})
</script>

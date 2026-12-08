<template>
  <div style="display:flex;flex-direction:column;gap:16px;max-width:920px">
    <n-card title="系统设置" size="small">
      <template #header-extra>
        <n-button size="small" :loading="loading" @click="loadSettings">刷新</n-button>
      </template>

      <n-alert type="info" :bordered="false" style="margin-bottom:16px">
        代理链路所需的系统配置由后台定时任务每 1 分钟同步到本地内存缓存，保存后将在下次定时刷新时生效。
      </n-alert>

      <n-spin :show="loading">
        <div v-if="!loading && settings.length === 0" style="padding:32px;text-align:center;color:#999">
          暂无系统配置项
        </div>

        <div v-else style="display:flex;flex-direction:column;gap:14px">
          <!-- 无分类配置：一级平铺 -->
          <SettingItem
            v-for="item in settingGroups.ungrouped"
            :key="item.key"
            :item="item"
            :saving="!!saving[item.key]"
            @save="(value) => saveValue(item, value)"
          />

          <!-- 有分类配置：按分类折叠 -->
          <n-collapse v-if="settingGroups.groups.length" v-model:expanded-names="expandedGroups">
            <n-collapse-item
              v-for="group in settingGroups.groups"
              :key="group.name"
              :name="group.name"
            >
              <template #header>
                <div style="display:flex;align-items:center;gap:8px">
                  <span style="font-weight:600;font-size:14px;color:#222">{{ group.name }}</span>
                  <n-tag size="tiny" type="info" :bordered="false">{{ group.items.length }} 项</n-tag>
                </div>
              </template>
              <div style="display:flex;flex-direction:column;gap:14px">
                <SettingItem
                  v-for="item in group.items"
                  :key="item.key"
                  :item="item"
                  :saving="!!saving[item.key]"
                  @save="(value) => saveValue(item, value)"
                />
              </div>
            </n-collapse-item>
          </n-collapse>
        </div>
      </n-spin>
    </n-card>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import {
  NAlert, NButton, NCard, NCollapse, NCollapseItem, NSpin, NTag, useMessage
} from 'naive-ui'
import SettingItem from '../../components/SettingItem.vue'
import { listSystemSettings, updateSystemSetting } from '../../api'

const message = useMessage()
const loading = ref(false)
const settings = ref([])
const saving = reactive({})
const expandedGroups = ref([])
const seenGroups = new Set()

// 后端返回的 category 决定分组；无 category 的配置保持一级平铺。
const settingGroups = computed(() => {
  const ungrouped = []
  const byCategory = new Map()
  for (const item of settings.value) {
    if (!item.category) {
      ungrouped.push(item)
      continue
    }
    let group = byCategory.get(item.category)
    if (!group) {
      group = { name: item.category, items: [] }
      byCategory.set(item.category, group)
    }
    group.items.push(item)
  }
  return { ungrouped, groups: [...byCategory.values()] }
})

function syncExpandedGroups() {
  for (const group of settingGroups.value.groups) {
    if (seenGroups.has(group.name)) continue
    seenGroups.add(group.name)
    expandedGroups.value.push(group.name)
  }
}

async function loadSettings() {
  loading.value = true
  try {
    const data = await listSystemSettings()
    settings.value = data || []
    syncExpandedGroups()
  } catch (e) {
    message.error(e.msg || '加载系统配置失败')
  } finally {
    loading.value = false
  }
}

async function saveValue(item, value) {
  saving[item.key] = true
  try {
    const updated = await updateSystemSetting(item.key, value)
    const idx = settings.value.findIndex((s) => s.key === updated.key)
    if (idx >= 0) settings.value[idx] = updated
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

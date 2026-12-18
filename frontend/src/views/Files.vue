<template>
  <div>
    <n-card title="图床" size="small">
      <template #header-extra>
        <span class="hint">有效期 {{ ttlHours }} 小时 · 过期后链接失效并自动删除</span>
      </template>

      <n-upload
        :show-file-list="false"
        :custom-request="handleUpload"
        accept="image/png,image/jpeg,image/gif,video/mp4,video/webm,video/quicktime,.mp4,.webm,.mov"
        multiple
      >
        <n-upload-dragger>
          <div class="drop">
            <n-icon size="30" class="drop-icon"><CloudUploadOutline /></n-icon>
            <div>拖拽图片或视频到此处，或点击选择</div>
            <div class="hint">支持 PNG / JPEG / GIF 图片、MP4 / WebM / MOV 视频，单个文件不超过 {{ fmtSize(maxSizeBytes) }}</div>
          </div>
        </n-upload-dragger>
      </n-upload>

      <div class="usage">
        <div class="usage-text">
          已用 {{ fmtSize(usedBytes) }}
          <span v-if="quotaBytes > 0"> / {{ fmtSize(quotaBytes) }}</span>
          <span v-else>（不限额）</span>
        </div>
        <n-progress
          v-if="quotaBytes > 0"
          type="line"
          :percentage="usedPercent"
          :show-indicator="false"
          :status="usedPercent >= 90 ? 'warning' : 'default'"
        />
      </div>

      <div v-if="files.length === 0" class="empty">还没有文件</div>
      <div v-else class="grid">
        <div v-for="f in files" :key="f.id" class="tile">
          <video
            v-if="isVideo(f)"
            class="thumb"
            :src="f.url"
            controls
            preload="metadata"
            playsinline
          ></video>
          <img v-else class="thumb" :src="f.url" :alt="f.token" loading="lazy" @click="openFile(f.url)" />
          <div class="tile-meta">
            <span v-if="isVideo(f)">视频 · {{ fmtSize(f.size) }}</span>
            <span v-else>{{ f.width }}×{{ f.height }} · {{ fmtSize(f.size) }}</span>
            <span :class="remainingSeconds(f) < 3600 ? 'expiring' : 'hint'">{{ remainingText(f) }}</span>
          </div>
          <div class="tile-actions">
            <n-button size="tiny" @click="copy('url', f)">复制链接</n-button>
            <n-button size="tiny" @click="copy('md', f)">Markdown</n-button>
            <n-button size="tiny" type="error" secondary @click="confirmDelete(f)">删除</n-button>
          </div>
        </div>
      </div>

      <n-pagination
        v-if="total > pageSize"
        v-model:page="page"
        :page-size="pageSize"
        :item-count="total"
        style="margin-top:14px;justify-content:flex-end"
        @update:page="load"
      />
    </n-card>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import {
  NCard, NUpload, NUploadDragger, NButton, NProgress, NPagination, NIcon,
  useMessage, useDialog
} from 'naive-ui'
import { CloudUploadOutline } from '@vicons/ionicons5'
import { listMyFiles, uploadFile, deleteMyFile } from '../api'
import { copyText } from '../utils'

const message = useMessage()
const dialog = useDialog()

const files = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const usedBytes = ref(0)
const quotaBytes = ref(0)
const ttlHours = ref(24)
const maxSizeBytes = ref(100 * 1024 * 1024)
const now = ref(Date.now())
let timer = null

const usedPercent = computed(() => {
  if (!quotaBytes.value) return 0
  return Math.min(100, Math.round((usedBytes.value / quotaBytes.value) * 100))
})

function fmtSize(n) {
  if (n == null) return '-'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

function remainingSeconds(f) {
  return Math.max(0, (new Date(f.expires_at).getTime() - now.value) / 1000)
}

function remainingText(f) {
  const s = remainingSeconds(f)
  if (s <= 0) return '已过期'
  if (s < 3600) return `剩 ${Math.ceil(s / 60)} 分钟`
  return `剩 ${Math.ceil(s / 3600)} 小时`
}

function isVideo(f) {
  return typeof f.mime === 'string' && f.mime.startsWith('video/')
}

function openFile(url) {
  window.open(url, '_blank', 'noopener')
}

async function load() {
  try {
    const d = await listMyFiles(page.value, pageSize.value)
    files.value = d.items || []
    total.value = d.total || 0
    usedBytes.value = d.used_bytes || 0
    quotaBytes.value = d.quota_bytes || 0
    ttlHours.value = d.ttl_hours || 24
    maxSizeBytes.value = d.max_size_bytes || 100 * 1024 * 1024
  } catch (e) {
    message.error(e.msg || '加载失败')
  }
}

async function handleUpload({ file, onFinish, onError }) {
  const raw = file.file
  if (!raw) {
    onError()
    return
  }
  if (raw.size > maxSizeBytes.value) {
    message.error(`单个文件不能超过 ${fmtSize(maxSizeBytes.value)}`)
    onError()
    return
  }
  try {
    const res = await uploadFile(raw)
    usedBytes.value = res.used_bytes
    quotaBytes.value = res.quota_bytes
    message.success('上传成功')
    onFinish()
    if (page.value !== 1) page.value = 1
    await load()
  } catch (e) {
    message.error(e.msg || '上传失败')
    onError()
  }
}

async function copy(kind, f) {
  let text = f.url
  if (kind === 'md') text = isVideo(f) ? `[video](${f.url})` : `![image](${f.url})`
  const ok = await copyText(text)
  if (ok) message.success('已复制')
  else message.error('复制失败，请手动复制')
}

function confirmDelete(f) {
  dialog.warning({
    title: '删除文件',
    content: '删除后链接立即失效，且不可恢复。确定删除？',
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await deleteMyFile(f.id)
        message.success('已删除')
        await load()
      } catch (e) {
        message.error(e.msg || '删除失败')
      }
    },
  })
}

onMounted(() => {
  load()
  timer = setInterval(() => { now.value = Date.now() }, 60 * 1000)
})

onUnmounted(() => {
  if (timer) clearInterval(timer)
})
</script>

<style scoped>
.hint {
  color: #909399;
  font-size: 12px;
}
.drop {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 10px 0;
}
.drop-icon {
  color: #909399;
}
.usage {
  margin: 14px 0 4px;
}
.usage-text {
  font-size: 13px;
  color: #606266;
  margin-bottom: 6px;
}
.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 14px;
  margin-top: 8px;
}
.tile {
  border: 1px solid #efeff5;
  border-radius: 8px;
  overflow: hidden;
  background: #fff;
}
.thumb {
  width: 100%;
  height: 150px;
  object-fit: cover;
  background: #f5f7fa;
  display: block;
}
img.thumb {
  cursor: zoom-in;
}
.tile-meta {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  color: #606266;
  padding: 8px 10px 0;
}
.tile-actions {
  display: flex;
  gap: 6px;
  padding: 8px 10px 10px;
}
.expiring {
  color: #d03050;
}
.empty {
  text-align: center;
  color: #909399;
  padding: 36px 0;
}
</style>

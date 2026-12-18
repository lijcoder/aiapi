<template>
  <div>
    <n-card title="图床管理" size="small">
      <template #header-extra>
        <n-space align="center">
          <n-input
            v-model:value="userIdInput"
            placeholder="用户 ID（留空=全部）"
            size="small"
            clearable
            style="width:180px"
            @keydown.enter="resetAndLoad"
            @clear="resetAndLoad"
          />
          <n-button size="small" @click="resetAndLoad">查询</n-button>
        </n-space>
      </template>

      <n-data-table
        :columns="columns"
        :data="rows"
        :loading="loading"
        :bordered="false"
        size="small"
        :scroll-x="980"
        :pagination="pagination"
        :remote="true"
        @update:page="onPage"
        @update:page-size="onPageSize"
        style="width:100%"
      />
    </n-card>
  </div>
</template>

<script setup>
import { ref, h, onMounted } from 'vue'
import {
  NCard, NDataTable, NInput, NButton, NSpace, useMessage, useDialog
} from 'naive-ui'
import { listAllFiles, deleteFileAdmin } from '../../api'
import { usePagination } from '../../composables/usePagination'
import { copyText, formatTime } from '../../utils'

const message = useMessage()
const dialog = useDialog()

const rows = ref([])
const loading = ref(false)
const userIdInput = ref('')
const { pagination, onPage, onPageSize, resetAndLoad } = usePagination(load)

function fmtSize(n) {
  if (n == null) return '-'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

function openImage(url) {
  window.open(url, '_blank', 'noopener')
}

function isVideo(row) {
  return typeof row.mime === 'string' && row.mime.startsWith('video/')
}

async function copyUrl(row) {
  const ok = await copyText(row.url)
  if (ok) message.success('已复制')
  else message.error('复制失败，请手动复制')
}

function confirmDelete(row) {
  dialog.warning({
    title: '删除文件',
    content: `确定删除 ID ${row.id}（用户 ${row.owner_id}）的文件？链接会立即失效。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await deleteFileAdmin(row.id)
        message.success('已删除')
        await load()
      } catch (e) {
        message.error(e.msg || '删除失败')
      }
    },
  })
}

const columns = [
  {
    title: '预览',
    key: 'preview',
    width: 78,
    render: row => {
      const style = 'width:46px;height:46px;object-fit:cover;border-radius:4px;cursor:zoom-in;background:#f5f7fa'
      if (isVideo(row)) {
        return h('video', {
          src: row.url,
          muted: true,
          preload: 'metadata',
          playsinline: true,
          style,
          onClick: () => openImage(row.url),
        })
      }
      return h('img', { src: row.url, style, onClick: () => openImage(row.url) })
    },
  },
  { title: 'ID', key: 'id', width: 70 },
  { title: '用户', key: 'owner_id', width: 80 },
  { title: '类型', key: 'mime', width: 110 },
  { title: '大小', key: 'size', width: 96, render: row => fmtSize(row.size) },
  { title: '尺寸', key: 'dims', width: 110, render: row => (isVideo(row) ? '-' : `${row.width}×${row.height}`) },
  { title: '过期时间', key: 'expires_at', width: 170, render: row => formatTime(row.expires_at) },
  { title: '创建时间', key: 'created_at', width: 170, render: row => formatTime(row.created_at) },
  {
    title: '操作',
    key: 'actions',
    width: 150,
    fixed: 'right',
    render: row => h(NSpace, { size: 6 }, {
      default: () => [
        h(NButton, { size: 'small', tertiary: true, type: 'info', onClick: () => copyUrl(row) }, { default: () => '复制链接' }),
        h(NButton, { size: 'small', tertiary: true, type: 'error', onClick: () => confirmDelete(row) }, { default: () => '删除' }),
      ],
    }),
  },
]

async function load() {
  loading.value = true
  try {
    const userId = Number(userIdInput.value) || 0
    const d = await listAllFiles({
      user_id: userId,
      page: pagination.value.page,
      page_size: pagination.value.pageSize,
    })
    rows.value = d.items || []
    pagination.value.itemCount = d.total || 0
  } catch (e) {
    message.error(e.msg || '加载失败')
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

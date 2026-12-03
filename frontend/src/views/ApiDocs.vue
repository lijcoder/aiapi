<template>
  <div class="docs-page">
    <header class="docs-header">
      <div class="docs-header-inner">
        <div class="docs-brand">
          <svg class="brand-logo" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" width="26" height="26">
            <rect width="32" height="32" rx="6" fill="#333" />
            <text x="16" y="22" text-anchor="middle" font-family="Arial,sans-serif" font-weight="bold" font-size="18" fill="#fff">AI</text>
          </svg>
          <span class="brand-name">AI API</span>
          <n-tag size="small" :bordered="false" type="success">接口文档</n-tag>
        </div>

        <n-button size="small" type="primary" secondary @click="goConsole">
          <template #icon>
            <n-icon>
              <ArrowBackOutline v-if="isLoggedIn" />
              <LogInOutline v-else />
            </n-icon>
          </template>
          {{ isLoggedIn ? '返回管理台' : '进入管理台' }}
        </n-button>
      </div>
    </header>

    <div class="docs-body">
      <aside v-if="toc.length" class="docs-toc">
        <div class="toc-title">目录</div>
        <nav class="toc-nav">
          <a
            v-for="item in toc"
            :key="item.id"
            :href="`#${item.id}`"
            class="toc-link"
            :class="{ 'toc-sub': item.level === 3, active: activeSection === item.id }"
            @click.prevent="scrollTo(item.id)"
          >
            {{ item.text }}
          </a>
        </nav>
      </aside>

      <main class="docs-main">
        <article class="markdown-card">
          <div class="markdown-body">
            <DocRenderer :nodes="nodes" />
          </div>
        </article>
      </main>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { NTag, NButton, NIcon } from 'naive-ui'
import { ArrowBackOutline, LogInOutline } from '@vicons/ionicons5'
import { useUser } from '../stores/user'
import { parseMdx } from '../utils/mdx'
import DocRenderer from '../components/docs/DocRenderer.vue'
import rawDocsMarkdown from '../docs/api-docs.md?raw'

const router = useRouter()
const { isLoggedIn } = useUser()

const origin = typeof window !== 'undefined' ? window.location.origin : 'http://localhost:8888'

const parsed = computed(() => {
  const source = rawDocsMarkdown.replaceAll('{{ORIGIN}}', origin)
  return parseMdx(source)
})

const nodes = computed(() => parsed.value.nodes)
const toc = computed(() => parsed.value.toc)

const activeSection = ref('')

function goConsole() {
  router.push(isLoggedIn.value ? '/' : '/login')
}

function scrollTo(id) {
  const el = document.getElementById(id)
  if (el) {
    el.scrollIntoView({ behavior: 'smooth', block: 'start' })
    activeSection.value = id
  }
}

function onScroll() {
  const t = toc.value
  if (!t.length) return
  const offset = 100
  let current = t[0].id
  for (const item of t) {
    const el = document.getElementById(item.id)
    if (el && el.getBoundingClientRect().top <= offset) {
      current = item.id
    }
  }
  activeSection.value = current
}

onMounted(() => {
  if (toc.value.length) {
    activeSection.value = toc.value[0].id
  }
  window.addEventListener('scroll', onScroll, { passive: true })
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll)
})
</script>

<style scoped>
.docs-page {
  min-height: 100vh;
  background: #f9f8f7;
  color: #333;
}

.docs-header {
  position: sticky;
  top: 0;
  z-index: 20;
  background: rgba(255, 255, 255, 0.96);
  backdrop-filter: blur(8px);
  border-bottom: 1px solid #e6e6e6;
}

.docs-header-inner {
  max-width: 1120px;
  margin: 0 auto;
  height: 56px;
  padding: 0 24px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.docs-brand {
  display: flex;
  align-items: center;
  gap: 10px;
}

.brand-logo {
  flex-shrink: 0;
}

.brand-name {
  font-size: 17px;
  font-weight: 700;
  color: #222;
  letter-spacing: 0.3px;
}

.docs-body {
  max-width: 1120px;
  margin: 0 auto;
  padding: 24px 24px 64px;
  display: flex;
  align-items: flex-start;
  gap: 28px;
}

.docs-toc {
  position: sticky;
  top: 78px;
  width: 210px;
  flex-shrink: 0;
}

.toc-title {
  font-size: 12px;
  font-weight: 600;
  color: #999;
  letter-spacing: 0.5px;
  margin-bottom: 10px;
  padding-left: 10px;
}

.toc-nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
  border-left: 1px solid #e5e5e5;
}

.toc-link {
  display: block;
  padding: 6px 10px 6px 12px;
  font-size: 13px;
  color: #555;
  text-decoration: none;
  border-left: 2px solid transparent;
  margin-left: -1px;
  transition: color 0.15s, border-color 0.15s, background 0.15s;
  border-radius: 0 4px 4px 0;
}

.toc-link.toc-sub {
  padding-left: 24px;
  font-size: 12.5px;
  color: #666;
}

.toc-link:hover {
  color: #18a058;
  background: rgba(24, 160, 88, 0.06);
}

.toc-link.active {
  color: #18a058;
  border-left-color: #18a058;
  font-weight: 600;
  background: rgba(24, 160, 88, 0.08);
}

.docs-main {
  flex: 1;
  min-width: 0;
}

.markdown-card {
  background: #fff;
  border: 1px solid #ebeef2;
  border-radius: 10px;
  padding: 32px 38px 42px;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.03);
}

/* ===== Markdown 排版样式 ===== */
.markdown-body {
  font-size: 14px;
  line-height: 1.75;
  color: #333;
}

.markdown-body :deep(.md-h1) {
  margin: 0 0 12px;
  font-size: 24px;
  font-weight: 700;
  color: #1f2329;
  line-height: 1.35;
}

.markdown-body :deep(.md-h2) {
  margin: 30px 0 14px;
  padding-bottom: 8px;
  border-bottom: 1px solid #eef0f3;
  font-size: 18px;
  font-weight: 700;
  color: #1f2329;
  scroll-margin-top: 76px;
}

.markdown-body :deep(.md-h3) {
  margin: 24px 0 10px;
  font-size: 15.5px;
  font-weight: 700;
  color: #222;
  scroll-margin-top: 76px;
}

.markdown-body :deep(.md-h4) {
  margin: 18px 0 8px;
  font-size: 14px;
  font-weight: 600;
  color: #333;
}

.markdown-body :deep(.md-p) {
  margin: 10px 0;
  color: #444;
}

.markdown-body :deep(.md-hr) {
  border: none;
  border-top: 1px solid #eef0f3;
  margin: 28px 0;
}

.markdown-body :deep(.md-list) {
  margin: 10px 0;
  padding-left: 20px;
  color: #444;
}

.markdown-body :deep(.md-list li) {
  margin: 6px 0;
}

.markdown-body :deep(.md-quote) {
  margin: 12px 0;
  padding: 10px 14px;
  background: #f4f9f6;
  border-left: 3px solid #18a058;
  border-radius: 0 6px 6px 0;
  color: #3a4a40;
  font-size: 13.5px;
}

.markdown-body :deep(a) {
  color: #18a058;
  text-decoration: none;
}

.markdown-body :deep(a:hover) {
  text-decoration: underline;
}

.markdown-body :deep(.md-chunk code) {
  font-family: 'SF Mono', 'Fira Code', Menlo, Consolas, monospace;
  font-size: 12.5px;
  padding: 2px 6px;
  border-radius: 4px;
  background: #f2f3f5;
  color: #1f2329;
}

/* ===== 表格 ===== */
.markdown-body :deep(.md-table-wrap) {
  margin: 10px 0 16px;
  overflow-x: auto;
  border: 1px solid #ebeef2;
  border-radius: 6px;
}

.markdown-body :deep(.md-table) {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.markdown-body :deep(.md-table th) {
  text-align: left;
  padding: 9px 12px;
  background: #fafbfc;
  color: #555;
  font-weight: 600;
  border-bottom: 1px solid #ebeef2;
  white-space: nowrap;
}

.markdown-body :deep(.md-table td) {
  padding: 9px 12px;
  border-bottom: 1px solid #f2f3f5;
  color: #444;
  vertical-align: top;
}

.markdown-body :deep(.md-table tbody tr:last-child td) {
  border-bottom: none;
}

@media (max-width: 960px) {
  .docs-toc {
    display: none;
  }
}

@media (max-width: 680px) {
  .docs-header-inner {
    padding: 0 14px;
  }

  .docs-body {
    padding: 16px 14px 40px;
  }

  .markdown-card {
    padding: 20px 18px 28px;
  }
}
</style>

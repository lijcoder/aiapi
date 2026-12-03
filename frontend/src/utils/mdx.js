// 类 MDX 解析器（零第三方依赖）：
// 将包含 Vue 组件标签的 Markdown 文档解析为 AST 节点树（供 DocRenderer.vue 渲染为真实 Vue 组件）
// 同时提取左侧自动目录（H2 / H3）。

function escapeHtml(str) {
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

function isSafeUrl(url) {
  const trimmed = url.trim()
  return (
    trimmed.startsWith('http://') ||
    trimmed.startsWith('https://') ||
    trimmed.startsWith('/') ||
    trimmed.startsWith('#')
  )
}

function renderInline(text) {
  const codeSpans = []
  const placeholderText = text.replace(/`([^`]+)`/g, (_, code) => {
    const idx = codeSpans.length
    codeSpans.push(`<code>${escapeHtml(code)}</code>`)
    return `\u0000CODE${idx}\u0000`
  })

  let out = escapeHtml(placeholderText)

  out = out.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_, label, url) => {
    if (!isSafeUrl(url)) return label
    const external = url.startsWith('http://') || url.startsWith('https://')
    const attrs = external ? ' target="_blank" rel="noopener noreferrer"' : ''
    return `<a href="${escapeHtml(url.trim())}"${attrs}>${label}</a>`
  })

  out = out.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  out = out.replace(/(^|[^*])\*([^*]+)\*(?!\*)/g, '$1<em>$2</em>')

  out = out.replace(/\u0000CODE(\d+)\u0000/g, (_, idx) => codeSpans[Number(idx)])
  return out
}

function splitTableRow(line) {
  const trimmed = line.trim().replace(/^\|/, '').replace(/\|$/, '')
  return trimmed.split('|').map((cell) => cell.trim())
}

function isTableSeparator(line) {
  if (!line || !line.includes('|')) return false
  const cells = splitTableRow(line)
  return cells.length > 0 && cells.every((c) => /^:?-{3,}:?$/.test(c))
}

function dedentLines(lines) {
  let minIndent = Infinity
  for (const line of lines) {
    if (!line.trim()) continue
    const match = line.match(/^(\s*)/)
    const indent = match ? match[1].length : 0
    if (indent < minIndent) minIndent = indent
  }
  if (!Number.isFinite(minIndent) || minIndent === 0) return lines
  return lines.map((line) => (line.trim() ? line.slice(minIndent) : ''))
}

function parseProps(attrStr) {
  const props = {}
  if (!attrStr) return props
  const re = /([a-zA-Z_][a-zA-Z0-9_-]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>/]+)))?/g
  let m
  while ((m = re.exec(attrStr)) !== null) {
    const key = m[1]
    const val = m[2] ?? m[3] ?? m[4]
    props[key] = val === undefined ? true : val
  }
  return props
}

// 修正正则：忽略代码块内的标签文本
const SELF_CLOSING_TAG_RE = /^<([A-Z][A-Za-z0-9]*)(\s+[^>]*?)?\s*\/>$/
const INLINE_PAIRED_TAG_RE = /^<([A-Z][A-Za-z0-9]*)(\s+[^>]*?)?\s*>(.*?)<\/\1>$/
const OPEN_TAG_RE = /^<([A-Z][A-Za-z0-9]*)(\s+[^>]*?)?\s*>$/
const CLOSE_TAG_RE = /^<\/([A-Z][A-Za-z0-9]*)\s*>$/

function isBlockStart(line, nextLine) {
  const t = line.trim()
  if (!t) return true
  if (t.startsWith('<!--')) return true
  if (/^```/.test(t)) return true
  if (
    SELF_CLOSING_TAG_RE.test(t) ||
    INLINE_PAIRED_TAG_RE.test(t) ||
    OPEN_TAG_RE.test(t) ||
    CLOSE_TAG_RE.test(t)
  ) {
    return true
  }
  if (/^#{1,4}\s+/.test(t)) return true
  if (/^(-{3,}|\*{3,}|_{3,})$/.test(t)) return true
  if (/^>\s?/.test(t)) return true
  if (/^[-*+]\s+/.test(t)) return true
  if (/^\d+\.\s+/.test(t)) return true
  if (t.includes('|') && isTableSeparator(nextLine)) return true
  return false
}

function collectTagInnerLines(lines, startIndex, tagName) {
  const inner = []
  let depth = 1
  let inFence = false
  let i = startIndex + 1

  while (i < lines.length) {
    const trimmed = lines[i].trim()
    if (/^```/.test(trimmed)) {
      inFence = !inFence
      inner.push(lines[i])
      i++
      continue
    }
    if (!inFence) {
      const openM = trimmed.match(OPEN_TAG_RE)
      const closeM = trimmed.match(CLOSE_TAG_RE)
      if (openM && openM[1] === tagName && !SELF_CLOSING_TAG_RE.test(trimmed)) {
        depth++
      } else if (closeM && closeM[1] === tagName) {
        depth--
        if (depth === 0) {
          i++
          break
        }
      }
    }
    inner.push(lines[i])
    i++
  }
  return { inner: dedentLines(inner), nextIndex: i }
}

function parseBlockNodes(lines, state, options = {}) {
  const { collectToc = true } = options
  const nodes = []
  const htmlBuf = []
  let i = 0

  function flushHtml() {
    if (!htmlBuf.length) return
    nodes.push({
      type: 'html',
      key: `html-${state.nodeSeq++}`,
      html: htmlBuf.join('\n'),
    })
    htmlBuf.length = 0
  }

  while (i < lines.length) {
    const line = lines[i]
    const trimmed = line.trim()

    if (!trimmed) { i++; continue }

    if (trimmed.startsWith('<!--')) {
      while (i < lines.length && !lines[i].includes('-->')) i++
      i++
      continue
    }

    const fenceMatch = trimmed.match(/^```(.*)$/)
    if (fenceMatch) {
      const lang = fenceMatch[1].trim()
      const codeLines = []
      i++
      while (i < lines.length && !lines[i].trim().startsWith('```')) {
        codeLines.push(lines[i])
        i++
      }
      if (i < lines.length) i++
      flushHtml()
      nodes.push({
        type: 'component',
        name: 'CodeBlock',
        key: `code-${state.nodeSeq++}`,
        props: { lang: lang || 'code', code: codeLines.join('\n') },
        children: [],
      })
      continue
    }

    // 修复：如果行内已经匹配了组件标签，flush 掉之前累积的 HTML，保证渲染顺序
    const selfCloseM = trimmed.match(SELF_CLOSING_TAG_RE)
    const inlinePairedM = trimmed.match(INLINE_PAIRED_TAG_RE)
    const openTagM = trimmed.match(OPEN_TAG_RE)

    if (selfCloseM || inlinePairedM || openTagM) {
      flushHtml()
      if (selfCloseM) {
        nodes.push({
          type: 'component',
          name: selfCloseM[1],
          key: `cmp-${state.nodeSeq++}`,
          props: parseProps(selfCloseM[2]),
          children: [],
        })
        i++
      } else if (inlinePairedM) {
        const tagName = inlinePairedM[1]
        const innerText = inlinePairedM[3].trim()
        nodes.push({
          type: 'component',
          name: tagName,
          key: `cmp-${state.nodeSeq++}`,
          props: parseProps(inlinePairedM[2]),
          children: innerText ? parseBlockNodes([innerText], state, { collectToc: false }) : [],
        })
        i++
      } else if (openTagM) {
        const tagName = openTagM[1]
        const { inner, nextIndex } = collectTagInnerLines(lines, i, tagName)
        i = nextIndex
        nodes.push({
          type: 'component',
          name: tagName,
          key: `cmp-${state.nodeSeq++}`,
          props: parseProps(openTagM[2]),
          children: parseBlockNodes(inner, state, { collectToc: false }),
        })
      }
      continue
    }

    if (CLOSE_TAG_RE.test(trimmed)) { i++; continue }

    const headingMatch = trimmed.match(/^(#{1,4})\s+(.+)$/)
    if (headingMatch) {
      const level = headingMatch[1].length
      const rawText = headingMatch[2].trim()
      state.headingSeq++
      const id = `doc-sec-${state.headingSeq}`
      if (collectToc && (level === 2 || level === 3)) {
        state.toc.push({ id, level, text: rawText.replace(/`([^`]+)`/g, '$1') })
      }
      htmlBuf.push(`<h${level} id="${id}" class="md-h${level}">${renderInline(rawText)}</h${level}>`)
      i++
      continue
    }

    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      htmlBuf.push('<hr class="md-hr" />')
      i++
      continue
    }

    if (trimmed.includes('|') && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
      const headers = splitTableRow(lines[i])
      i += 2
      const rows = []
      while (i < lines.length && lines[i].trim() && lines[i].includes('|')) {
        rows.push(splitTableRow(lines[i]))
        i++
      }
      htmlBuf.push(
        `<div class="md-table-wrap"><table class="md-table"><thead><tr>${headers.map((h) => `<th>${renderInline(h)}</th>`).join('')}</tr></thead><tbody>${rows.map((row) => `<tr>${headers.map((_, idx) => `<td>${renderInline(row[idx] || '')}</td>`).join('')}</tr>`).join('')}</tbody></table></div>`
      )
      continue
    }

    if (/^>\s?/.test(trimmed)) {
      const quoteLines = []
      while (i < lines.length && /^>\s?/.test(lines[i].trim())) {
        quoteLines.push(lines[i].trim().replace(/^>\s?/, ''))
        i++
      }
      htmlBuf.push(`<blockquote class="md-quote">${quoteLines.map((l) => renderInline(l)).join('<br />')}</blockquote>`)
      continue
    }

    if (/^[-*+]\s+/.test(trimmed)) {
      const items = []
      while (i < lines.length && /^[-*+]\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^[-*+]\s+/, ''))
        i++
      }
      htmlBuf.push(`<ul class="md-list">${items.map((item) => `<li>${renderInline(item)}</li>`).join('')}</ul>`)
      continue
    }

    if (/^\d+\.\s+/.test(trimmed)) {
      const items = []
      while (i < lines.length && /^\d+\.\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^\d+\.\s+/, ''))
        i++
      }
      htmlBuf.push(`<ol class="md-list md-ol">${items.map((item) => `<li>${renderInline(item)}</li>`).join('')}</ol>`)
      continue
    }

    const paraLines = []
    while (i < lines.length && !isBlockStart(lines[i], lines[i + 1])) {
      paraLines.push(lines[i].trim())
      i++
    }
    if (paraLines.length) {
      htmlBuf.push(`<p class="md-p">${renderInline(paraLines.join(' '))}</p>`)
    } else {
      i++
    }
  }
  flushHtml()
  return nodes
}

export function parseMdx(source) {
  const lines = String(source || '').replace(/\r\n?/g, '\n').split('\n')
  const state = { toc: [], headingSeq: 0, nodeSeq: 0 }
  const nodes = parseBlockNodes(lines, state, { collectToc: true })
  return { nodes, toc: state.toc }
}

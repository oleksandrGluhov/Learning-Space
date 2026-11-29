// Допоміжні функції для виділення тексту в PDF-в'юері.
// "client"-координати — як у getBoundingClientRect (відносно вікна);
// "page"-координати — частки (0..1) ширини і висоти сторінки (.pdf-page-box).

const MIN_SIDE = 1 // прямокутники тонші за 1px ігноруємо

/** Прямокутники лише виділеного тексту (без прямокутників цілих елементів, які теж віддає Range). */
function textRects(range) {
  const root = range.commonAncestorContainer
  const nodes = []
  if (root.nodeType === Node.TEXT_NODE) {
    nodes.push(root)
  } else {
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
    while (walker.nextNode()) nodes.push(walker.currentNode)
  }

  const rects = []
  for (const node of nodes) {
    if (!node.parentElement?.closest('.textLayer') || !range.intersectsNode(node)) continue
    const part = document.createRange()
    part.selectNodeContents(node)
    if (node === range.startContainer) part.setStart(node, range.startOffset)
    if (node === range.endContainer) part.setEnd(node, range.endOffset)
    for (const r of part.getClientRects()) {
      if (r.width > MIN_SIDE && r.height > MIN_SIDE) rects.push(r)
    }
  }
  return rects
}

/** Виділення всередині в'ювера: { text, rects } або null, якщо виділеного тексту немає. */
export function readSelection(scrollEl) {
  const sel = window.getSelection()
  if (!sel || sel.rangeCount === 0 || sel.isCollapsed) return null
  const range = sel.getRangeAt(0)
  if (!scrollEl.contains(range.commonAncestorContainer)) return null

  const text = sel.toString().replace(/\s+/g, ' ').trim()
  const rects = textRects(range)
  if (!text || rects.length === 0) return null
  return { text, rects }
}

/** Де показати панель: по центру над прямокутниками (client-координати). */
export function anchorOf(rects) {
  const left = Math.min(...rects.map((r) => r.left))
  const right = Math.max(...rects.map((r) => r.right))
  return {
    x: (left + right) / 2,
    top: Math.min(...rects.map((r) => r.top)),
    bottom: Math.max(...rects.map((r) => r.bottom)),
  }
}

const clamp01 = (v) => Math.min(1, Math.max(0, v))

/** Розкладає client-прямокутники по сторінках: [{ page, rects: [{x, y, w, h}] }], page — з 1. */
export function toPageRects(scrollEl, clientRects) {
  const boxes = Array.from(scrollEl.querySelectorAll('.pdf-page-box')).map((el) => ({
    page: Number(el.dataset.index) + 1,
    rect: el.getBoundingClientRect(),
  }))

  const byPage = new Map()
  for (const r of clientRects) {
    const cx = r.left + r.width / 2
    const cy = r.top + r.height / 2
    const box = boxes.find(
      (b) => cx >= b.rect.left && cx <= b.rect.right && cy >= b.rect.top && cy <= b.rect.bottom,
    )
    if (!box) continue

    const x = clamp01((r.left - box.rect.left) / box.rect.width)
    const y = clamp01((r.top - box.rect.top) / box.rect.height)
    const right = clamp01((r.right - box.rect.left) / box.rect.width)
    const bottom = clamp01((r.bottom - box.rect.top) / box.rect.height)
    const list = byPage.get(box.page) ?? []
    list.push({ x, y, w: right - x, h: bottom - y })
    byPage.set(box.page, list)
  }
  return Array.from(byPage, ([page, rects]) => ({ page, rects }))
}

/** Виділення, на яке натиснули (client-координати), і де для нього показати панель. */
export function findHighlightAt(scrollEl, highlights, clientX, clientY) {
  for (const box of scrollEl.querySelectorAll('.pdf-page-box')) {
    const b = box.getBoundingClientRect()
    if (clientX < b.left || clientX > b.right || clientY < b.top || clientY > b.bottom) continue

    const page = Number(box.dataset.index) + 1
    const fx = (clientX - b.left) / b.width
    const fy = (clientY - b.top) / b.height
    for (const h of highlights) {
      if (h.page !== page) continue
      const r = h.rects.find((q) => fx >= q.x && fx <= q.x + q.w && fy >= q.y && fy <= q.y + q.h)
      if (r) {
        return {
          id: h.id,
          anchor: {
            x: b.left + (r.x + r.w / 2) * b.width,
            top: b.top + r.y * b.height,
            bottom: b.top + (r.y + r.h) * b.height,
          },
        }
      }
    }
    return null // курсор над сторінкою, але не над виділенням
  }
  return null
}

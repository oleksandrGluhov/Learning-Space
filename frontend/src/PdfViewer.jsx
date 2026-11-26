import {
  memo,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { getDocument, GlobalWorkerOptions, TextLayer } from 'pdfjs-dist'
import 'pdfjs-dist/web/pdf_viewer.css'

GlobalWorkerOptions.workerSrc = new URL(
  'pdfjs-dist/build/pdf.worker.min.mjs',
  import.meta.url,
).toString()

const MIN_SCALE = 0.5
const MAX_SCALE = 4
const PADDING = 16 // відступ навколо сторінок, px
const COMMIT_DELAY = 200 // мс паузи після зуму, перш ніж перемалювати canvas
const MAX_DPR = 2
const MAX_CANVAS_SIDE = 4096 // обмеження розміру canvas у фізичних пікселях

const clamp = (v, min, max) => Math.min(max, Math.max(min, v))

/**
 * Одна сторінка: canvas + текстовий шар (для виділення тексту).
 *
 * Подвійний буфер: нова версія малюється в пам'яті, поза DOM, і підміняє стару
 * (host.replaceChildren) лише коли повністю готова. Поки вона малюється, на екрані
 * лишається попередній кадр, тому canvas ніколи не очищається "на очах" — білого миготіння немає.
 */
const PdfPageView = memo(function PdfPageView({ pdf, pageNumber, width }) {
  const hostRef = useRef(null)

  useEffect(() => {
    const host = hostRef.current
    let cancelled = false
    let renderTask = null
    let textLayer = null

    ;(async () => {
      const page = await pdf.getPage(pageNumber)
      if (cancelled) return

      const base = page.getViewport({ scale: 1 })
      const viewport = page.getViewport({ scale: width / base.width })

      const dpr = clamp(
        Math.min(window.devicePixelRatio || 1, MAX_DPR),
        1,
        Math.max(1, MAX_CANVAS_SIDE / viewport.width),
      )

      const canvas = document.createElement('canvas')
      canvas.className = 'pdf-canvas'
      canvas.width = Math.floor(viewport.width * dpr)
      canvas.height = Math.floor(viewport.height * dpr)

      renderTask = page.render({
        canvas,
        viewport,
        transform: dpr === 1 ? undefined : [dpr, 0, 0, dpr, 0, 0],
      })

      const textDiv = document.createElement('div')
      textDiv.className = 'textLayer'
      textDiv.style.setProperty('--total-scale-factor', String(viewport.scale))
      textLayer = new TextLayer({
        textContentSource: page.streamTextContent(),
        container: textDiv,
        viewport,
      })

      await Promise.all([renderTask.promise, textLayer.render()])
      if (cancelled) return
      host.replaceChildren(canvas, textDiv)
    })().catch((err) => {
      // скасування рендеру при зміні розміру/розмонтуванні — не помилка
      if (!cancelled) console.error(err)
    })

    return () => {
      cancelled = true
      renderTask?.cancel()
      textLayer?.cancel()
    }
  }, [pdf, pageNumber, width])

  return <div ref={hostRef} className="pdf-page-host" />
})

/**
 * Усі сторінки PDF підряд. Наближення — Ctrl + колесо (pinch на тачпаді так само).
 *
 * Зум у два етапи:
 *  - liveScale   — миттєвий: міняє лише розмір блоків сторінок, готовий кадр розтягується через CSS;
 *  - renderScale — з яким реально малюється canvas; ставиться один раз після паузи в зумі.
 * Віртуалізація: canvas є лише у сторінок у зоні видимості ± 1 екран.
 *
 * `file` — URL PDF. Завантажуємо його як Blob і віддаємо pdf.js як дані.
 */
export default function PdfViewer({ file }) {
  const scrollRef = useRef(null)
  const liveRef = useRef(1)
  const commitTimerRef = useRef(null)
  const anchorRef = useRef(null) // точка під курсором, яку тримаємо на місці при зумі

  const [pdf, setPdf] = useState(null)
  const [loadError, setLoadError] = useState(false)
  const [ratios, setRatios] = useState([]) // висота / ширина кожної сторінки
  const [containerWidth, setContainerWidth] = useState(0)
  const [liveScale, setLiveScale] = useState(1)
  const [renderScale, setRenderScale] = useState(1)
  const [visible, setVisible] = useState(() => new Set())

  // Завантаження: fetch -> Blob -> дані для pdf.js; заодно беремо пропорції всіх сторінок
  useEffect(() => {
    const controller = new AbortController()
    let cancelled = false
    let task = null

    setPdf(null)
    setRatios([])
    setVisible(new Set())
    setLoadError(false)
    ;(async () => {
      const res = await fetch(file, { signal: controller.signal })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      const blob = await res.blob()
      const data = new Uint8Array(await blob.arrayBuffer())

      task = getDocument({ data })
      const doc = await task.promise
      const pages = await Promise.all(
        Array.from({ length: doc.numPages }, (_, i) => doc.getPage(i + 1)),
      )
      if (cancelled) return
      setRatios(
        pages.map((p) => {
          const v = p.getViewport({ scale: 1 })
          return v.height / v.width
        }),
      )
      setPdf(doc)
    })().catch((err) => {
      if (!cancelled && err.name !== 'AbortError') setLoadError(true)
    })

    return () => {
      cancelled = true
      controller.abort()
      task?.destroy()
    }
  }, [file])

  // Ширина колонки -> ширина сторінки при scale = 1 ("по ширині колонки")
  useEffect(() => {
    const el = scrollRef.current
    if (!el) return
    const update = () => setContainerWidth(el.clientWidth)
    update()
    const ro = new ResizeObserver(update)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  // Зум: Ctrl + колесо. Слухач нативний і не passive, інакше не вийде
  // зупинити зум усієї сторінки браузером.
  useEffect(() => {
    const el = scrollRef.current
    if (!el) return

    const onWheel = (e) => {
      if (!e.ctrlKey) return
      e.preventDefault()

      const delta = clamp(e.deltaY, -25, 25)
      const next = clamp(liveRef.current * Math.exp(-delta * 0.01), MIN_SCALE, MAX_SCALE)
      if (next === liveRef.current) return

      const rect = el.getBoundingClientRect()
      const cx = e.clientX - rect.left
      const cy = e.clientY - rect.top
      anchorRef.current = {
        cx,
        cy,
        ratioX: (el.scrollLeft + cx) / el.scrollWidth,
        ratioY: (el.scrollTop + cy) / el.scrollHeight,
      }

      liveRef.current = next
      setLiveScale(next)

      clearTimeout(commitTimerRef.current)
      commitTimerRef.current = setTimeout(() => setRenderScale(next), COMMIT_DELAY)
    }

    el.addEventListener('wheel', onWheel, { passive: false })
    return () => {
      el.removeEventListener('wheel', onWheel)
      clearTimeout(commitTimerRef.current)
    }
  }, [])

  // Після зміни розмірів блоків повертаємо точку під курсором на місце
  useLayoutEffect(() => {
    const el = scrollRef.current
    const a = anchorRef.current
    if (!el || !a) return
    el.scrollLeft = a.ratioX * el.scrollWidth - a.cx
    el.scrollTop = a.ratioY * el.scrollHeight - a.cy
    anchorRef.current = null
  }, [liveScale])

  const fitWidth = Math.max(0, containerWidth - PADDING * 2)
  const ready = Boolean(pdf) && ratios.length > 0 && fitWidth > 0

  // Віртуалізація: малюємо сторінки лише в зоні видимості ± 1 екран
  useEffect(() => {
    const root = scrollRef.current
    if (!root || !ready) return

    const io = new IntersectionObserver(
      (entries) => {
        setVisible((prev) => {
          const next = new Set(prev)
          for (const e of entries) {
            const i = Number(e.target.dataset.index)
            if (e.isIntersecting) next.add(i)
            else next.delete(i)
          }
          return next
        })
      },
      { root, rootMargin: '100% 0px' },
    )
    root.querySelectorAll('[data-index]').forEach((el) => io.observe(el))
    return () => io.disconnect()
  }, [ready])

  const liveWidth = fitWidth * liveScale
  const renderWidth = fitWidth * renderScale

  return (
    <div className="pdf-scroll" ref={scrollRef}>
      <div className="pdf-pages">
        {loadError && <p className="pdf-status">Не вдалося завантажити PDF</p>}
        {!pdf && !loadError && <p className="pdf-status">Завантаження…</p>}
        {ready &&
          ratios.map((ratio, i) => (
            <div
              key={i}
              className="pdf-page-box"
              data-index={i}
              style={{ width: liveWidth, height: liveWidth * ratio }}
            >
              {visible.has(i) && (
                <div
                  className="pdf-page-inner"
                  style={{
                    width: renderWidth,
                    height: renderWidth * ratio,
                    // між "миттєвим" і відмальованим зумом розтягуємо готовий кадр
                    transform: `scale(${liveScale / renderScale})`,
                  }}
                >
                  <PdfPageView pdf={pdf} pageNumber={i + 1} width={renderWidth} />
                </div>
              )}
            </div>
          ))}
      </div>
    </div>
  )
}

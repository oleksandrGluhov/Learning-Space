import { useEffect, useState } from 'react'
import * as api from './api.js'

/** Виділення одного файлу: завантажуються з бекенду, додаються й видаляються через нього. */
export default function useHighlights(fileId) {
  const [highlights, setHighlights] = useState([])
  const [error, setError] = useState(null)

  useEffect(() => {
    const controller = new AbortController()
    setHighlights([])
    setError(null)
    api
      .getHighlights(fileId, controller.signal)
      .then(setHighlights)
      .catch((err) => {
        if (err.name !== 'AbortError') setError(err.message)
      })
    return () => controller.abort()
  }, [fileId])

  // pages: [{ page, rects }] — виділення, що тягнеться через кілька сторінок, зберігається по запису на сторінку
  const add = async (color, pages) => {
    try {
      const created = await Promise.all(pages.map((p) => api.createHighlight(fileId, { ...p, color })))
      setHighlights((prev) => [...prev, ...created])
      setError(null)
    } catch (err) {
      setError(err.message)
    }
  }

  const remove = async (id) => {
    try {
      await api.deleteHighlight(id)
      setHighlights((prev) => prev.filter((h) => h.id !== id))
      setError(null)
    } catch (err) {
      setError(err.message)
    }
  }

  return { highlights, error, add, remove }
}

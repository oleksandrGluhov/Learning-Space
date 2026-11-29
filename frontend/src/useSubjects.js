import { useCallback, useEffect, useRef, useState } from 'react'
import * as api from './api.js'

// Як часто перепитувати список, поки хоч один файл розпізнається.
const OCR_POLL_MS = 3000

/**
 * Список предметів разом з файлами.
 * Після кожної зміни список перезавантажується повністю: даних мало,
 * тож оптимістичні оновлення не потрібні. Старий список лишається на екрані,
 * поки приходить новий, тому меню не блимає.
 *
 * Поки хоч один файл має ocrStatus 'running', список перепитується кожні
 * OCR_POLL_MS мс; коли таких файлів нема і при розмонтуванні таймер зупиняється.
 * Фонові опитування тихі: вони не вмикають loading, не показують банер помилки
 * (невдалий запит просто повторюється на наступному тіку) і не чіпають меню.
 */
export default function useSubjects() {
  const [state, setState] = useState({ subjects: null, error: null })
  const abortRef = useRef(null)

  // opts.silent — фонове опитування: помилка не потрапляє в state.error.
  // reload передають і в onClick, тож перший аргумент може бути подією кліку без поля silent.
  const reload = useCallback(async (opts) => {
    const silent = opts?.silent === true
    abortRef.current?.abort()
    const controller = new AbortController()
    abortRef.current = controller
    try {
      const subjects = await api.getSubjects(controller.signal)
      setState({ subjects, error: null })
    } catch (err) {
      if (err.name === 'AbortError') return
      if (silent) return
      setState((prev) => ({ ...prev, error: err.message }))
    }
  }, [])

  useEffect(() => {
    reload()
    return () => abortRef.current?.abort()
  }, [reload])

  // Залежимо від булевого значення, а не від списку: один стабільний таймер на весь час розпізнавання.
  const hasRunning = !!state.subjects?.some((s) => s.files.some((f) => f.ocrStatus === 'running'))

  useEffect(() => {
    if (!hasRunning) return
    const timer = setInterval(() => reload({ silent: true }), OCR_POLL_MS)
    return () => clearInterval(timer)
  }, [hasRunning, reload])

  // Виконує зміну, потім оновлює список. Помилка зміни йде викликачу.
  const mutate =
    (fn) =>
    async (...args) => {
      const result = await fn(...args)
      await reload()
      return result
    }

  return {
    subjects: state.subjects,
    error: state.error,
    loading: state.subjects === null && state.error === null,
    reload,
    addSubject: mutate(api.createSubject),
    renameSubject: mutate(api.renameSubject),
    removeSubject: mutate(api.deleteSubject),
    addFile: mutate(api.uploadFile),
    renameFile: mutate(api.renameFile),
    removeFile: mutate(api.deleteFile),
    startOcr: mutate(api.startOcr),
  }
}

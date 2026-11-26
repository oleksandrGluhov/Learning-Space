import { useCallback, useEffect, useRef, useState } from 'react'
import * as api from './api.js'

/**
 * Список предметів разом з файлами.
 * Після кожної зміни список перезавантажується повністю: даних мало,
 * тож оптимістичні оновлення не потрібні. Старий список лишається на екрані,
 * поки приходить новий, тому меню не блимає.
 */
export default function useSubjects() {
  const [state, setState] = useState({ subjects: null, error: null })
  const abortRef = useRef(null)

  const reload = useCallback(async () => {
    abortRef.current?.abort()
    const controller = new AbortController()
    abortRef.current = controller
    try {
      const subjects = await api.getSubjects(controller.signal)
      setState({ subjects, error: null })
    } catch (err) {
      if (err.name === 'AbortError') return
      setState((prev) => ({ ...prev, error: err.message }))
    }
  }, [])

  useEffect(() => {
    reload()
    return () => abortRef.current?.abort()
  }, [reload])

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
  }
}

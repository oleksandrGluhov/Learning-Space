import { useCallback, useEffect, useState } from 'react'
import * as api from '../api.js'

/**
 * Нотатки одного предмета (без тіл). version — лічильник з App: коли він змінюється
 * (модель створила нотатку), список завантажується знову.
 */
export default function useNotes(subjectId, version) {
  const [notes, setNotes] = useState([])
  const [error, setError] = useState(null)

  useEffect(() => {
    const controller = new AbortController()
    api
      .getNotes(subjectId, controller.signal)
      .then((list) => {
        setNotes(list)
        setError(null)
      })
      .catch((err) => {
        if (err.name !== 'AbortError') setError(err.message)
      })
    return () => controller.abort()
  }, [subjectId, version])

  // Видалення з перезавантаженням списку, як у useSubjects (без оптимістичних оновлень).
  const remove = useCallback(
    async (id) => {
      await api.deleteNote(id)
      setNotes(await api.getNotes(subjectId))
    },
    [subjectId],
  )

  return { notes, error, remove }
}

import { useEffect, useState } from 'react'
import Markdown from 'react-markdown'
import * as api from '../api.js'

/**
 * Перегляд нотатки: markdown без сирого HTML (react-markdown будує React-елементи).
 * onClose знімає вибір, якщо нотатку не вдалося відкрити (видалена або бекенд недоступний).
 */
export default function NoteView({ noteId, onClose }) {
  const [note, setNote] = useState(null)
  const [error, setError] = useState(null)

  useEffect(() => {
    const controller = new AbortController()
    setNote(null)
    setError(null)
    api
      .getNote(noteId, controller.signal)
      .then(setNote)
      .catch((err) => {
        if (err.name !== 'AbortError') setError(err.message)
      })
    return () => controller.abort()
  }, [noteId])

  if (error) {
    return (
      <div className="note-view">
        <p className="menu-error" role="alert">
          Не вдалося відкрити нотатку: {error}
        </p>
        <button type="button" className="menu-btn" onClick={onClose}>
          Закрити
        </button>
      </div>
    )
  }
  if (!note) return <p className="pdf-status">Завантаження…</p>

  return (
    <article className="note-view">
      <h1 className="note-view__title">{note.title}</h1>
      <div className="note-view__body">
        <Markdown>{note.body}</Markdown>
      </div>
    </article>
  )
}

import { useEffect, useRef, useState } from 'react'
import * as api from '../api.js'
import usePersistedState from '../usePersistedState.js'

const MAX_MESSAGES = 100 // скільки реплік тримаємо в localStorage
export const MAX_CONTEXTS = 5 // скільки фрагментів документа можна додати до одного питання

// Історія для моделі: лише репліки користувача, на які була відповідь
// (питання, що закінчилось помилкою, у розмову не потрапляє).
function buildHistory(messages) {
  const history = []
  messages.forEach((m, i) => {
    if (m.role === 'user' && messages[i + 1]?.role !== 'model') return
    history.push({ role: m.role, text: m.text, contexts: m.contexts ?? [] })
  })
  return history
}

/**
 * Одна спільна розмова з моделлю. Історія зберігається в localStorage.
 * fileId — відкритий файл (може бути null); onNotesCreated(notes) викликається, коли модель створила нотатки.
 */
export default function useChat({ fileId = null, onNotesCreated } = {}) {
  const [messages, setMessages] = usePersistedState('learnin.chat', [])
  const [pending, setPending] = useState(false)
  const [error, setError] = useState(null)
  const abortRef = useRef(null)

  // Закрили сторінку чи компонент — відповідь на питання вже нікому не потрібна.
  useEffect(() => () => abortRef.current?.abort(), [])

  // contexts — тексти виділених фрагментів документа, додані до питання
  async function ask(question, contexts = []) {
    if (pending) return
    const controller = new AbortController()
    abortRef.current = controller
    const history = buildHistory(messages)
    setPending(true)
    setError(null)
    setMessages((prev) => [...prev, { role: 'user', text: question, contexts }].slice(-MAX_MESSAGES))
    try {
      const { answer, createdNotes } = await api.askChat(question, contexts, history, fileId, controller.signal)
      setMessages((prev) => [...prev, { role: 'model', text: answer }].slice(-MAX_MESSAGES))
      if (createdNotes?.length) onNotesCreated?.(createdNotes)
    } catch (err) {
      if (err.name === 'AbortError') return
      setError(err.message)
    } finally {
      if (!controller.signal.aborted) setPending(false)
    }
  }

  const clear = () => {
    abortRef.current?.abort()
    setMessages([])
    setPending(false)
    setError(null)
  }

  return { messages, pending, error, ask, clear }
}

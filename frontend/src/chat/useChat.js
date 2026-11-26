import { useEffect, useRef, useState } from 'react'
import * as api from '../api.js'
import usePersistedState from '../usePersistedState.js'

const MAX_MESSAGES = 100 // скільки реплік тримаємо в localStorage

// Історія для моделі: лише репліки користувача, на які була відповідь
// (питання, що закінчилось помилкою, у розмову не потрапляє).
function buildHistory(messages) {
  const history = []
  messages.forEach((m, i) => {
    if (m.role === 'user' && messages[i + 1]?.role !== 'model') return
    history.push({ role: m.role, text: m.text })
  })
  return history
}

/** Одна спільна розмова з моделлю. Історія зберігається в localStorage. */
export default function useChat() {
  const [messages, setMessages] = usePersistedState('learnin.chat', [])
  const [pending, setPending] = useState(false)
  const [error, setError] = useState(null)
  const abortRef = useRef(null)

  // Закрили сторінку чи компонент — відповідь на питання вже нікому не потрібна.
  useEffect(() => () => abortRef.current?.abort(), [])

  async function ask(question) {
    if (pending) return
    const controller = new AbortController()
    abortRef.current = controller
    const history = buildHistory(messages)
    setPending(true)
    setError(null)
    setMessages((prev) => [...prev, { role: 'user', text: question }].slice(-MAX_MESSAGES))
    try {
      const { answer } = await api.askChat(question, history, controller.signal)
      setMessages((prev) => [...prev, { role: 'model', text: answer }].slice(-MAX_MESSAGES))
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

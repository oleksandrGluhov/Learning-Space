import { useEffect, useRef, useState } from 'react'
import useChat from './useChat.js'

// Чат із моделлю. Ні від файлів, ні від предметів не залежить.
export default function Chat() {
  const { messages, pending, error, ask, clear } = useChat()
  const [draft, setDraft] = useState('')
  const listRef = useRef(null)

  // Нове повідомлення, індикатор або помилка — прокручуємо вниз.
  useEffect(() => {
    const el = listRef.current
    if (el) el.scrollTop = el.scrollHeight
  }, [messages, pending, error])

  const submit = () => {
    const question = draft.trim()
    if (!question || pending) return
    setDraft('')
    ask(question)
  }

  const onKeyDown = (e) => {
    // isComposing: Enter, яким підтверджують ввід через IME, не має надсилати питання
    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault()
      submit()
    }
  }

  return (
    <section className="chat">
      <header className="chat__header">
        <h2>Чат</h2>
        {messages.length > 0 && (
          <button type="button" className="menu-link" onClick={clear}>
            Очистити
          </button>
        )}
      </header>

      <div className="chat__list" ref={listRef}>
        {messages.length === 0 && !pending && !error && <p className="chat__hint">Постав питання.</p>}
        {messages.map((m, i) => (
          <div key={i} className={`chat__msg chat__msg--${m.role}`}>
            {m.text}
          </div>
        ))}
        {pending && <div className="chat__msg chat__msg--model chat__msg--pending">Думаю…</div>}
        {error && <div className="chat__error">{error}</div>}
      </div>

      <form
        className="chat__form"
        onSubmit={(e) => {
          e.preventDefault()
          submit()
        }}
      >
        <textarea
          className="chat__input"
          rows={2}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={onKeyDown}
          placeholder="Питання (Enter — надіслати)"
          disabled={pending}
        />
        <button type="submit" className="menu-btn chat__send" disabled={pending || !draft.trim()}>
          Надіслати
        </button>
      </form>
    </section>
  )
}

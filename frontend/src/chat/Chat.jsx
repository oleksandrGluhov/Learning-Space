import { useEffect, useRef, useState } from 'react'
import useChat from './useChat.js'

// Квадратна картка з виділеним фрагментом документа (як вкладення в Claude).
function ContextCard({ text, onRemove }) {
  return (
    <div className="ctx-card" title={text}>
      <span className="ctx-card__text">{text}</span>
      {onRemove && (
        <button type="button" className="ctx-card__remove" onClick={onRemove} aria-label="Прибрати фрагмент">
          ×
        </button>
      )}
    </div>
  )
}

// Чат із моделлю. Фрагменти документа приходять пропсами; fileId — відкритий файл, щоб модель знала,
// про який документ і предмет мова; onNotesCreated — модель створила нотатки (оновити список).
export default function Chat({ contexts, fileId, onRemoveContext, onClearContexts, onNotesCreated }) {
  const { messages, pending, error, ask, clear } = useChat({ fileId, onNotesCreated })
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
    ask(
      question,
      contexts.map((c) => c.text),
    )
    onClearContexts()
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
            {m.contexts?.length > 0 && (
              <div className="ctx-cards">
                {m.contexts.map((text, k) => (
                  <ContextCard key={k} text={text} />
                ))}
              </div>
            )}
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
        {contexts.length > 0 && (
          <div className="ctx-cards">
            {contexts.map((c) => (
              <ContextCard key={c.id} text={c.text} onRemove={() => onRemoveContext(c.id)} />
            ))}
          </div>
        )}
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

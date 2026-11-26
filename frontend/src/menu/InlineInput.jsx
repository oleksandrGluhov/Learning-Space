import { useEffect, useRef, useState } from 'react'

/**
 * Поле введення назви прямо в меню. Enter — зберегти, Esc — скасувати.
 * `onSubmit(name)` — async: якщо кине помилку, її текст з'явиться під полем,
 * а поле лишиться відкритим. Після успіху батько сам прибирає компонент.
 */
export default function InlineInput({ initial = '', placeholder, label, maxLength = 100, onSubmit, onCancel }) {
  const [value, setValue] = useState(initial)
  const [error, setError] = useState(null)
  const [busy, setBusy] = useState(false)
  const inputRef = useRef(null)

  useEffect(() => {
    inputRef.current?.select()
  }, [])

  // після помилки поле знову стає активним — повертаємо в нього курсор
  useEffect(() => {
    if (!busy) inputRef.current?.focus()
  }, [busy])

  const submit = async () => {
    if (busy) return
    const name = value.trim()
    if (!name) {
      setError('Назва не може бути порожньою')
      return
    }
    if (name === initial) {
      onCancel()
      return
    }
    setBusy(true)
    setError(null)
    try {
      await onSubmit(name)
    } catch (err) {
      setError(err.message)
      setBusy(false)
    }
  }

  const onKeyDown = (e) => {
    if (e.key === 'Enter') {
      e.preventDefault()
      submit()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      if (!busy) onCancel()
    }
  }

  // Клік повз порожнє або незмінене поле закриває його
  const onBlur = () => {
    if (!busy && value.trim() === initial) onCancel()
  }

  return (
    <div className="menu-inline">
      <input
        ref={inputRef}
        className="menu-input"
        value={value}
        maxLength={maxLength}
        placeholder={placeholder}
        aria-label={label ?? placeholder}
        aria-invalid={error ? 'true' : undefined}
        disabled={busy}
        autoFocus
        onChange={(e) => setValue(e.target.value)}
        onKeyDown={onKeyDown}
        onBlur={onBlur}
      />
      {error && (
        <p className="menu-error" role="alert">
          {error}
        </p>
      )}
    </div>
  )
}

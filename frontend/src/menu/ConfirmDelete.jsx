import { useEffect, useRef, useState } from 'react'

/**
 * Підтвердження видалення прямо в рядку меню, без модальних вікон.
 * `onConfirm()` — async: помилка показується під кнопками.
 * Фокус спершу на «Ні», щоб випадкове натискання Enter нічого не видалило.
 */
export default function ConfirmDelete({ text, onConfirm, onCancel }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)
  const cancelRef = useRef(null)

  useEffect(() => {
    cancelRef.current?.focus()
  }, [])

  const confirm = async () => {
    setBusy(true)
    setError(null)
    try {
      await onConfirm()
    } catch (err) {
      setError(err.message)
      setBusy(false)
    }
  }

  const onKeyDown = (e) => {
    if (e.key === 'Escape' && !busy) onCancel()
  }

  return (
    <div className="menu-confirm" onKeyDown={onKeyDown}>
      <p className="menu-confirm__text">{text}</p>
      <div className="menu-confirm__buttons">
        <button type="button" className="menu-btn menu-btn--danger" disabled={busy} onClick={confirm}>
          {busy ? 'Видалення…' : 'Так'}
        </button>
        <button type="button" className="menu-btn" ref={cancelRef} disabled={busy} onClick={onCancel}>
          Ні
        </button>
      </div>
      {error && (
        <p className="menu-error" role="alert">
          {error}
        </p>
      )}
    </div>
  )
}

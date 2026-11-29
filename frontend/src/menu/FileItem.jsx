import { useEffect, useState } from 'react'
import ConfirmDelete from './ConfirmDelete.jsx'
import InlineInput from './InlineInput.jsx'
import RowMenu from './RowMenu.jsx'

// Підписи значка стану розпізнавання.
const OCR_BADGE = {
  running: 'розпізнається…',
  done: '✓ розпізнано',
  failed: '⚠ помилка',
}

/**
 * Рядок файлу. `mode`: null | 'rename' | 'delete'.
 * onSelect — відкрити; onMode — перемкнути режим; onRename(name), onDelete() і onOcr() — async
 * (onOcr запускає розпізнавання і відхиляється з Error, текст якого прийшов із сервера).
 */
export default function FileItem({ file, active, mode, onSelect, onMode, onRename, onDelete, onOcr }) {
  // Хуки мають виконуватися на кожному рендері, тому стоять перед ранніми return.
  const [startError, setStartError] = useState(null)

  // Після наступного перезавантаження списку рядок помилки запуску зникає.
  useEffect(() => {
    setStartError(null)
  }, [file])

  const status = file.ocrStatus ?? null
  // Пункт запуску залежить лише від hasText === false: старі файли (null) і документи з текстом його не мають.
  // Після збою той самий пункт називається «Повторити»; обидва одночасно ніколи не показуються.
  const canOcr = file.hasText === false && (status === null || status === 'failed')
  const failed = status === 'failed'
  // Підказка значка помилки (title і aria-label); ocrError приходить від бекенду вже узагальненим.
  const failedHint = failed
    ? file.ocrError
      ? `Розпізнавання не вдалося: ${file.ocrError}. Виберіть «Повторити» в меню файлу.`
      : 'Розпізнавання не вдалося. Виберіть «Повторити» в меню файлу.'
    : undefined

  // Помилка запуску не йде нагору: RowMenu ігнорує повернений проміс.
  const runOcr = async () => {
    setStartError(null)
    try {
      await onOcr()
    } catch (err) {
      if (err.name !== 'AbortError') setStartError(err.message)
    }
  }

  if (mode === 'rename') {
    return (
      <li className="menu-file">
        <InlineInput
          initial={file.name}
          label={`Нова назва файлу ${file.name}`}
          maxLength={200}
          onSubmit={onRename}
          onCancel={() => onMode(null)}
        />
      </li>
    )
  }

  if (mode === 'delete') {
    return (
      <li className="menu-file">
        <ConfirmDelete text={`Видалити файл «${file.name}»?`} onConfirm={onDelete} onCancel={() => onMode(null)} />
      </li>
    )
  }

  return (
    <li className="menu-file">
      <div className={`menu-row${active ? ' is-active' : ''}`}>
        <button
          type="button"
          className="menu-row__main"
          aria-current={active ? 'true' : undefined}
          title={file.name}
          onClick={onSelect}
        >
          <span className="menu-file__icon" aria-hidden="true">
            📄
          </span>
          <span className="menu-row__name">{file.name}</span>
        </button>
        {status && (
          <span className={`ocr-badge ocr-badge--${status}`} role="status" title={failedHint} aria-label={failedHint}>
            {OCR_BADGE[status]}
          </span>
        )}
        <RowMenu
          label={`Дії для файлу ${file.name}`}
          items={[
            ...(canOcr ? [{ label: failed ? 'Повторити' : 'Розпізнати текст', onClick: runOcr }] : []),
            { label: 'Перейменувати', onClick: () => onMode('rename') },
            { label: 'Видалити', danger: true, onClick: () => onMode('delete') },
          ]}
        />
      </div>
      {startError && (
        <p className="menu-error" role="alert">
          {startError}
        </p>
      )}
    </li>
  )
}

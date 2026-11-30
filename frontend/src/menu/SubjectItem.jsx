import { useRef, useState } from 'react'
import NoteList from '../notes/NoteList.jsx'
import ConfirmDelete from './ConfirmDelete.jsx'
import FileItem from './FileItem.jsx'
import InlineInput from './InlineInput.jsx'
import RowMenu from './RowMenu.jsx'

/** Кнопка «+ Додати файл» зі схованим <input type="file"> і станом завантаження. */
function AddFile({ onUpload }) {
  const inputRef = useRef(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)

  const onChange = async (e) => {
    const file = e.target.files?.[0]
    e.target.value = '' // щоб можна було вибрати той самий файл ще раз
    if (!file) return
    setBusy(true)
    setError(null)
    try {
      await onUpload(file)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <li className="menu-file">
      <input ref={inputRef} type="file" accept="application/pdf" hidden onChange={onChange} />
      <button
        type="button"
        className="menu-add menu-add--file"
        disabled={busy}
        onClick={() => inputRef.current?.click()}
      >
        {busy ? 'Завантаження…' : '+ Додати файл'}
      </button>
      {error && (
        <p className="menu-error" role="alert">
          {error}
        </p>
      )}
    </li>
  )
}

/**
 * Предмет зі списком файлів.
 * modeFor(type, id) повертає режим рядка ('rename' | 'delete' | null),
 * setMode(type, id, mode) його змінює (режим одночасно лише в одного рядка).
 */
export default function SubjectItem({
  subject,
  expanded,
  onToggle,
  modeFor,
  setMode,
  api,
  selectedFileId,
  onSelectFile,
  notesVersion,
  selectedNoteId,
  onSelectNote,
  onNoteRemoved,
}) {
  const mode = modeFor('subject', subject.id)
  const clearMode = () => setMode() // без аргументів — закрити редактор

  let header
  if (mode === 'rename') {
    header = (
      <InlineInput
        initial={subject.name}
        label={`Нова назва предмета ${subject.name}`}
        onSubmit={async (name) => {
          await api.renameSubject(subject.id, name)
          clearMode()
        }}
        onCancel={clearMode}
      />
    )
  } else if (mode === 'delete') {
    const n = subject.files.length
    header = (
      <ConfirmDelete
        text={`Видалити предмет «${subject.name}»${n > 0 ? ` і файли в ньому (${n})` : ''}?`}
        onConfirm={async () => {
          await api.removeSubject(subject.id)
          clearMode()
        }}
        onCancel={clearMode}
      />
    )
  } else {
    header = (
      <div className="menu-row menu-row--subject">
        <button
          type="button"
          className="menu-row__main"
          aria-expanded={expanded}
          title={subject.name}
          onClick={onToggle}
        >
          <span className="menu-chevron" aria-hidden="true">
            {expanded ? '▾' : '▸'}
          </span>
          {subject.color && <span className="menu-dot" style={{ background: subject.color }} aria-hidden="true" />}
          <span className="menu-row__name">{subject.name}</span>
        </button>
        <RowMenu
          label={`Дії для предмета ${subject.name}`}
          items={[
            { label: 'Перейменувати', onClick: () => setMode('subject', subject.id, 'rename') },
            { label: 'Видалити', danger: true, onClick: () => setMode('subject', subject.id, 'delete') },
          ]}
        />
      </div>
    )
  }

  return (
    <li className="menu-subject">
      {header}
      {expanded && (
        <ul className="menu-files">
          {subject.files.map((file) => (
            <FileItem
              key={file.id}
              file={file}
              active={file.id === selectedFileId}
              mode={modeFor('file', file.id)}
              onSelect={() => onSelectFile(file.id)}
              onMode={(m) => setMode('file', file.id, m)}
              onRename={async (name) => {
                await api.renameFile(file.id, name)
                clearMode()
              }}
              onDelete={async () => {
                await api.removeFile(file.id)
                clearMode()
              }}
              onOcr={() => api.startOcr(file.id)}
            />
          ))}
          <AddFile
            onUpload={async (f) => {
              const created = await api.addFile(subject.id, f)
              onSelectFile(created.id)
            }}
          />
          <NoteList
            subjectId={subject.id}
            version={notesVersion}
            selectedNoteId={selectedNoteId}
            onSelectNote={onSelectNote}
            onRemoved={onNoteRemoved}
          />
        </ul>
      )}
    </li>
  )
}

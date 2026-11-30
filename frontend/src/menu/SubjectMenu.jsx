import { useState } from 'react'
import usePersistedState from '../usePersistedState.js'
import InlineInput from './InlineInput.jsx'
import SubjectItem from './SubjectItem.jsx'

/**
 * Ліве меню: предмети і файли в них.
 * `api` — результат useSubjects(); `selectedFileId` / `onSelectFile` — який файл відкрито;
 * `selectedNoteId` / `onSelectNote` — яку нотатку відкрито; `notesVersion` — лічильник, зміна якого
 * перезавантажує нотатки; `onNoteRemoved(id)` — нотатку видалено.
 */
export default function SubjectMenu({
  api,
  selectedFileId,
  onSelectFile,
  notesVersion,
  selectedNoteId,
  onSelectNote,
  onNoteRemoved,
}) {
  const { subjects, loading, error, reload } = api

  // null = стан ще не збережено → усі предмети розгорнуті
  const [expanded, setExpanded] = usePersistedState('learnin.expandedSubjects', null)

  // Один відкритий редактор на все меню:
  // { type: 'new-subject' } | { type: 'subject' | 'file', id, mode: 'rename' | 'delete' } | null
  const [editing, setEditing] = useState(null)

  const modeFor = (type, id) => (editing?.type === type && editing.id === id ? editing.mode : null)
  const setMode = (type, id, mode) => setEditing(mode ? { type, id, mode } : null)

  const isExpanded = (id) => expanded === null || expanded.includes(id)

  const toggle = (id) =>
    setExpanded((prev) => {
      const open = prev ?? subjects.map((s) => s.id)
      return open.includes(id) ? open.filter((x) => x !== id) : [...open, id]
    })

  const creating = editing?.type === 'new-subject'

  return (
    <nav className="menu" aria-label="Предмети і файли">
      <h2>Меню</h2>

      {error && (
        <div className="menu-banner" role="alert">
          <span>{subjects ? 'Не вдалося оновити список' : 'Не вдалося завантажити'}: {error}</span>
          <button type="button" className="menu-link" onClick={reload}>
            Повторити
          </button>
        </div>
      )}

      {loading && <p className="menu-status">Завантаження…</p>}

      {subjects && subjects.length === 0 && !creating && (
        <p className="menu-status">Предметів ще немає. Створіть перший.</p>
      )}

      {subjects && (
        <ul className="menu-subjects">
          {subjects.map((subject) => (
            <SubjectItem
              key={subject.id}
              subject={subject}
              expanded={isExpanded(subject.id)}
              onToggle={() => toggle(subject.id)}
              modeFor={modeFor}
              setMode={setMode}
              api={api}
              selectedFileId={selectedFileId}
              onSelectFile={onSelectFile}
              notesVersion={notesVersion}
              selectedNoteId={selectedNoteId}
              onSelectNote={onSelectNote}
              onNoteRemoved={onNoteRemoved}
            />
          ))}
        </ul>
      )}

      {subjects &&
        (creating ? (
          <InlineInput
            placeholder="Назва предмета"
            onSubmit={async (name) => {
              const created = await api.addSubject(name)
              // новий предмет одразу розгорнутий, навіть якщо інші згорнуті
              setExpanded((prev) => (prev === null || prev.includes(created.id) ? prev : [...prev, created.id]))
              setEditing(null)
            }}
            onCancel={() => setEditing(null)}
          />
        ) : (
          <button type="button" className="menu-add" onClick={() => setEditing({ type: 'new-subject' })}>
            + Новий предмет
          </button>
        ))}
    </nav>
  )
}

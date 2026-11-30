import { useState } from 'react'
import ConfirmDelete from '../menu/ConfirmDelete.jsx'
import RowMenu from '../menu/RowMenu.jsx'
import useNotes from './useNotes.js'

/**
 * Нотатки предмета в лівому меню (рядки <li> усередині списку файлів предмета).
 * Нічого не показує, поки нотаток немає.
 */
export default function NoteList({ subjectId, version, selectedNoteId, onSelectNote, onRemoved }) {
  const { notes, error, remove } = useNotes(subjectId, version)
  const [deletingId, setDeletingId] = useState(null)

  if (error) {
    return (
      <li className="menu-file">
        <p className="menu-error" role="alert">
          Нотатки: {error}
        </p>
      </li>
    )
  }
  if (notes.length === 0) return null

  return (
    <>
      <li className="menu-notes__title">Нотатки</li>
      {notes.map((note) =>
        deletingId === note.id ? (
          <li key={note.id} className="menu-file">
            <ConfirmDelete
              text={`Видалити нотатку «${note.title}»?`}
              onConfirm={async () => {
                await remove(note.id)
                setDeletingId(null)
                onRemoved(note.id)
              }}
              onCancel={() => setDeletingId(null)}
            />
          </li>
        ) : (
          <li key={note.id} className="menu-file">
            <div className={`menu-row${note.id === selectedNoteId ? ' is-active' : ''}`}>
              <button
                type="button"
                className="menu-row__main"
                aria-current={note.id === selectedNoteId ? 'true' : undefined}
                title={note.title}
                onClick={() => onSelectNote(note.id)}
              >
                <span className="menu-file__icon" aria-hidden="true">
                  📝
                </span>
                <span className="menu-row__name">{note.title}</span>
              </button>
              <RowMenu
                label={`Дії для нотатки ${note.title}`}
                items={[{ label: 'Видалити', danger: true, onClick: () => setDeletingId(note.id) }]}
              />
            </div>
          </li>
        ),
      )}
    </>
  )
}

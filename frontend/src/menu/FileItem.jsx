import ConfirmDelete from './ConfirmDelete.jsx'
import InlineInput from './InlineInput.jsx'
import RowMenu from './RowMenu.jsx'

/**
 * Рядок файлу. `mode`: null | 'rename' | 'delete'.
 * onSelect — відкрити; onMode — перемкнути режим; onRename(name) і onDelete() — async.
 */
export default function FileItem({ file, active, mode, onSelect, onMode, onRename, onDelete }) {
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
        <RowMenu
          label={`Дії для файлу ${file.name}`}
          items={[
            { label: 'Перейменувати', onClick: () => onMode('rename') },
            { label: 'Видалити', danger: true, onClick: () => onMode('delete') },
          ]}
        />
      </div>
    </li>
  )
}

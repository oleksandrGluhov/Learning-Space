import { HIGHLIGHT_COLORS } from './highlightColors.js'

const HALF_WIDTH = 170 // приблизна половина ширини панелі — щоб не виїжджала за край вікна
const GAP = 8

/**
 * Плаваюча панель над виділенням.
 *  - kind="select": кольори + «Додати контекст»;
 *  - kind="highlight": лише «Зняти виділення» (натиснули на вже підсвічений текст).
 * mousedown не дає панелі забрати фокус, інакше виділення в PDF зніметься до кліку.
 */
export default function SelectionToolbar({ kind, anchor, onColor, onAddContext, onRemove }) {
  const left = Math.min(Math.max(anchor.x, HALF_WIDTH), window.innerWidth - HALF_WIDTH)
  const above = anchor.top > 64
  const style = above
    ? { left, top: anchor.top - GAP, transform: 'translate(-50%, -100%)' }
    : { left, top: anchor.bottom + GAP, transform: 'translateX(-50%)' }

  return (
    <div className="sel-toolbar" style={style} onMouseDown={(e) => e.preventDefault()}>
      {kind === 'select' ? (
        <>
          {HIGHLIGHT_COLORS.map((c) => (
            <button
              key={c.id}
              type="button"
              className="sel-toolbar__dot"
              style={{ background: c.fill, borderColor: c.border }}
              aria-label={`Виділити кольором: ${c.id}`}
              onClick={() => onColor(c.id)}
            />
          ))}
          <span className="sel-toolbar__divider" />
          <button type="button" className="sel-toolbar__action" onClick={onAddContext}>
            Додати контекст
          </button>
        </>
      ) : (
        <button type="button" className="sel-toolbar__action" onClick={onRemove}>
          Зняти виділення
        </button>
      )}
    </div>
  )
}

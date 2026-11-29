import { useEffect, useMemo, useState } from 'react'
import { fileUrl } from './api.js'
import Chat from './chat/Chat.jsx'
import { MAX_CONTEXTS } from './chat/useChat.js'
import SubjectMenu from './menu/SubjectMenu.jsx'
import PdfViewer from './PdfViewer.jsx'
import usePersistedState from './usePersistedState.js'
import useSubjects from './useSubjects.js'

export default function App() {
  const [status, setStatus] = useState('...')
  const subjectsApi = useSubjects()
  const { subjects } = subjectsApi
  const [selectedFileId, setSelectedFileId] = usePersistedState('learnin.selectedFileId', null)
  // Фрагменти документа, додані кнопкою «Додати контекст»; йдуть із наступним питанням у чат
  const [contexts, setContexts] = useState([])

  const addContext = (text) =>
    setContexts((prev) =>
      prev.length >= MAX_CONTEXTS || prev.some((c) => c.text === text)
        ? prev
        : [...prev, { id: `${Date.now()}-${Math.random()}`, text }],
    )

  useEffect(() => {
    fetch('/api/health')
      .then((r) => r.json())
      .then((data) => setStatus(data.status))
      .catch(() => setStatus('backend недоступний'))
  }, [])

  const selectedFile = useMemo(
    () => subjects?.flatMap((s) => s.files).find((f) => f.id === selectedFileId) ?? null,
    [subjects, selectedFileId],
  )

  // Файл, який був відкритий, видалили (тут або в іншій вкладці) — знімаємо вибір.
  // Поки список ще не завантажено (subjects === null), нічого не чіпаємо.
  useEffect(() => {
    if (subjects && selectedFileId !== null && !selectedFile) setSelectedFileId(null)
  }, [subjects, selectedFileId, selectedFile, setSelectedFileId])

  return (
    <div className="layout">
      <aside className="column column--left">
        <SubjectMenu api={subjectsApi} selectedFileId={selectedFileId} onSelectFile={setSelectedFileId} />
      </aside>

      <main className="column column--center">
        {selectedFile ? (
          <>
            <p className="file-title">{selectedFile.name}</p>
            {/* key скидає зум і стан в’ювера при зміні файлу */}
            <PdfViewer
              key={selectedFile.id}
              file={fileUrl(selectedFile.id)}
              fileId={selectedFile.id}
              onAddContext={addContext}
            />
          </>
        ) : (
          <p className="pdf-status">Оберіть файл у меню</p>
        )}
      </main>

      <aside className="column column--right">
        <Chat
          contexts={contexts}
          onRemoveContext={(id) => setContexts((prev) => prev.filter((c) => c.id !== id))}
          onClearContexts={() => setContexts([])}
        />
        <p className="backend-status">Статус бекенду: {status}</p>
      </aside>
    </div>
  )
}

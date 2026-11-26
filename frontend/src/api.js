// Тонкі обгортки над fetch для бекенду (/api проксується Vite на Go).

async function request(method, url, body, signal) {
  const init = { method, signal }
  if (body instanceof FormData) {
    init.body = body // Content-Type з boundary виставить браузер
  } else if (body !== undefined) {
    init.headers = { 'Content-Type': 'application/json' }
    init.body = JSON.stringify(body)
  }

  let res
  try {
    res = await fetch(url, init)
  } catch (err) {
    if (err.name === 'AbortError') throw err
    throw new Error('Бекенд недоступний')
  }

  if (!res.ok) {
    let message = null
    try {
      message = (await res.json()).error ?? null
    } catch {
      // тіло не JSON (наприклад, проксі Vite, коли бекенд вимкнений)
    }
    if (!message) {
      message = res.status >= 500 ? 'Бекенд недоступний' : `Помилка ${res.status}`
    }
    throw new Error(message)
  }
  return res.status === 204 ? null : res.json()
}

export const getSubjects = (signal) => request('GET', '/api/subjects', undefined, signal)
export const createSubject = (name) => request('POST', '/api/subjects', { name })
export const renameSubject = (id, name) => request('PATCH', `/api/subjects/${id}`, { name })
export const deleteSubject = (id) => request('DELETE', `/api/subjects/${id}`)

export const uploadFile = (subjectId, file) => {
  const form = new FormData()
  form.append('file', file)
  return request('POST', `/api/subjects/${subjectId}/files`, form)
}
export const renameFile = (id, name) => request('PATCH', `/api/files/${id}`, { name })
export const deleteFile = (id) => request('DELETE', `/api/files/${id}`)

export const fileUrl = (id) => `/api/files/${id}/content`

// Чат: відповідь приходить повністю (без стрімінгу), тож запит може тривати кілька секунд.
export const askChat = (question, history, signal) => request('POST', '/api/chat', { question, history }, signal)

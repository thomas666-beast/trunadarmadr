let csrf = ''
let onUnauthorized = null

export const setCsrf = (token) => { csrf = token || '' }
export const setUnauthorizedHandler = (fn) => { onUnauthorized = fn }

export class ApiError extends Error {
  constructor(status, message, code = '') {
    super(message)
    this.status = status
    this.code = code
  }
}

async function request(method, path, headers, body) {
  if (method !== 'GET' && csrf) headers['X-CSRF-Token'] = csrf

  let res
  try {
    res = await fetch('/api/v1' + path, {
      method,
      headers,
      credentials: 'same-origin',
      body,
    })
  } catch {
    throw new ApiError(0, 'network error', 'network')
  }

  const text = await res.text()
  let data = null
  if (text) {
    try { data = JSON.parse(text) } catch { data = { error: text } }
  }
  if (!res.ok) {
    if (res.status === 401 && path !== '/login' && onUnauthorized) onUnauthorized()
    throw new ApiError(res.status, data?.error || res.statusText || 'request failed', data?.code)
  }
  return data
}

export function api(method, path, body) {
  const headers = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  return request(method, path, headers, body !== undefined ? JSON.stringify(body) : undefined)
}

// Sends a File as the raw request body; the name travels in X-Filename.
export function upload(path, file) {
  return request('POST', path, {
    'Content-Type': file.type || 'application/octet-stream',
    'X-Filename': encodeURIComponent(file.name),
  }, file)
}

export const get = (path) => api('GET', path)
export const post = (path, body) => api('POST', path, body ?? {})
export const put = (path, body) => api('PUT', path, body ?? {})

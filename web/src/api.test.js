import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, get, post, setCsrf, setUnauthorizedHandler } from './api'

function mockFetch(status, body) {
  const fn = vi.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    statusText: 'x',
    text: async () => (body === undefined ? '' : JSON.stringify(body)),
  })
  vi.stubGlobal('fetch', fn)
  return fn
}

afterEach(() => { vi.unstubAllGlobals(); setCsrf(''); setUnauthorizedHandler(null) })

describe('api', () => {
  it('sends the CSRF token on unsafe methods only', async () => {
    const f = mockFetch(200, { ok: true })
    setCsrf('tok')
    await get('/me')
    await post('/messages', { a: 1 })
    expect(f.mock.calls[0][1].headers['X-CSRF-Token']).toBeUndefined()
    expect(f.mock.calls[1][1].headers['X-CSRF-Token']).toBe('tok')
    expect(f.mock.calls[1][1].credentials).toBe('same-origin')
  })

  it('throws ApiError with the server message', async () => {
    mockFetch(409, { error: 'nope' })
    await expect(post('/x')).rejects.toMatchObject({ status: 409, message: 'nope' })
    await expect(post('/x')).rejects.toBeInstanceOf(ApiError)
  })

  it('calls the unauthorized handler on 401 except for login', async () => {
    const h = vi.fn()
    setUnauthorizedHandler(h)
    mockFetch(401, { error: 'no' })
    await expect(get('/me')).rejects.toThrow()
    expect(h).toHaveBeenCalledTimes(1)
    await expect(post('/login', {})).rejects.toThrow()
    expect(h).toHaveBeenCalledTimes(1)
  })
})

describe('api network failure', () => {
  it('maps a rejected fetch to ApiError status 0 / code network', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('fail')))
    await expect(get('/me')).rejects.toMatchObject({ status: 0, code: 'network' })
  })
})

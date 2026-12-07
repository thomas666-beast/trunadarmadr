import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { fingerprintCheck, formatFingerprint, isValidHost, normalizeFingerprint } from './validate'

vi.mock('../api', () => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }))
import { get, post, put } from '../api'
import { useAdmin } from '../stores/admin'

const FP = 'A87D2138BF4B8338F5D43DC6865F90F7'

describe('validate', () => {
  it('normalizes fingerprints in common notations', () => {
    expect(normalizeFingerprint(FP.toLowerCase())).toBe(FP)
    expect(normalizeFingerprint(FP.match(/.{4}/g).join(' '))).toBe(FP)
    expect(normalizeFingerprint(FP.match(/.{2}/g).join(':'))).toBe(FP)
    expect(normalizeFingerprint('abc')).toBeNull()
    expect(normalizeFingerprint(FP + '0')).toBeNull()
  })
  it('formats in groups of four', () => {
    expect(formatFingerprint(FP)).toBe('A87D 2138 BF4B 8338 F5D4 3DC6 865F 90F7')
  })
  it('checks pasted fingerprints', () => {
    expect(fingerprintCheck('', FP)).toBe('empty')
    expect(fingerprintCheck('zz', FP)).toBe('invalid')
    expect(fingerprintCheck(formatFingerprint(FP).toLowerCase(), FP)).toBe('match')
    expect(fingerprintCheck('0'.repeat(32), FP)).toBe('mismatch')
  })
  it('validates hosts', () => {
    for (const h of ['trunadarmadr.slash.com', 'localhost:9443', ' a.b-c.d:1 ']) expect(isValidHost(h)).toBe(true)
    for (const h of ['', 'bad host', 'x.com:0', 'x.com:99999', '-x.com', 'https://x.com']) expect(isValidHost(h)).toBe(false)
  })
})

describe('admin store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.resetAllMocks()
    get.mockResolvedValue({ peers: [{ host: 'a:1', state: 'x', actions: ['accept', 'reject'] }, { host: 'b:2', actions: [] }] })
  })

  it('lists peers waiting for an accept decision', async () => {
    const admin = useAdmin()
    await admin.loadPeers()
    expect(admin.waiting.map((p) => p.host)).toEqual(['a:1'])
  })

  it('keeps the colon in host paths and reloads afterwards', async () => {
    post.mockResolvedValue({ status: 'active' })
    const admin = useAdmin()
    await admin.peerAction('localhost:9443', 'accept')
    expect(post).toHaveBeenCalledWith('/admin/peers/localhost:9443/accept')
    expect(get).toHaveBeenCalledWith('/admin/peers')
  })

  it('reloads peers even when a request fails', async () => {
    post.mockRejectedValue(new Error('502'))
    const admin = useAdmin()
    await expect(admin.requestPeer('x.com', '')).rejects.toThrow('502')
    expect(get).toHaveBeenCalledWith('/admin/peers')
  })

  it('sets quotas', async () => {
    put.mockResolvedValue({})
    await useAdmin().setQuota('a:1', 50)
    expect(put).toHaveBeenCalledWith('/admin/peers/a:1/quota', { per_hour: 50 })
  })
})

describe('admin store: users and audit', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.resetAllMocks()
    get.mockResolvedValue({ users: [{ username: 'carol', role: 'user', is_active: true }], entries: [] })
    post.mockResolvedValue({})
  })

  it('creates a user and reloads the list', async () => {
    const admin = useAdmin()
    await admin.createUser('dave', 'pw', 'user')
    expect(post).toHaveBeenCalledWith('/admin/users', { username: 'dave', password: 'pw', role: 'user' })
    expect(admin.users).toHaveLength(1)
  })

  it('enables and disables through the right endpoints', async () => {
    const admin = useAdmin()
    await admin.setUserActive('carol', false)
    await admin.setUserActive('carol', true)
    expect(post).toHaveBeenNthCalledWith(1, '/admin/users/carol/disable')
    expect(post).toHaveBeenNthCalledWith(2, '/admin/users/carol/enable')
  })

  it('resets passwords', async () => {
    await useAdmin().resetPassword('carol', 'new-secret')
    expect(post).toHaveBeenCalledWith('/admin/users/carol/password', { password: 'new-secret' })
  })

  it('builds the audit query with filters and paging', async () => {
    await useAdmin().loadAudit({ action: 'user_created', peer: 'x:1', limit: 51, offset: 50 })
    const url = get.mock.calls[0][0]
    expect(url).toContain('/admin/audit?')
    expect(url).toContain('limit=51')
    expect(url).toContain('offset=50')
    expect(url).toContain('action=user_created')
    expect(url).toContain('peer=x%3A1')
    await useAdmin().loadAudit()
    expect(get.mock.calls[1][0]).not.toContain('action=')
  })
})

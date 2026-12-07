import { describe, expect, it } from 'vitest'
import { isValidAddress } from './address'
import { normalizeDelivery, normalizeFolders } from './normalize'

describe('isValidAddress', () => {
  it('accepts user@host and user@host:port', () => {
    for (const a of ['bob@slash.com', 'bob@localhost:9443', ' Bob.Smith@a-b.example.com '])
      expect(isValidAddress(a)).toBe(true)
  })
  it('rejects malformed addresses', () => {
    for (const a of ['', 'bob', 'bob@', '@x.com', 'bob@x.com:0', 'bob@x.com:70000', 'a b@x.com', 'bob@-x.com', 'a@b@c'])
      expect(isValidAddress(a)).toBe(false)
  })
})

describe('normalizers', () => {
  it('folders: accepts strings, objects, and falls back', () => {
    expect(normalizeFolders(['inbox', 'sent']).map((f) => f.name)).toEqual(['inbox', 'sent'])
    expect(normalizeFolders({ folders: [{ name: 'inbox', unread: 3 }] })[0].unread).toBe(3)
    expect(normalizeFolders(null).map((f) => f.name)).toEqual(['inbox', 'sent'])
  })
  it('delivery: accepts arrays, wrapped arrays and single objects', () => {
    expect(normalizeDelivery({ deliveries: [{ peer: 'x', status: 'sent', attempts: 1 }] })[0])
      .toEqual({ peer: 'x', status: 'sent', attempts: 1, error: '' })
    expect(normalizeDelivery({ status: 'queued', last_error: 'boom' })[0].error).toBe('boom')
    expect(normalizeDelivery(null)).toEqual([])
  })
})

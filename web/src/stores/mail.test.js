import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../api', () => ({ get: vi.fn(), post: vi.fn(), api: vi.fn() }))
import { api, get, post } from '../api'
import { PAGE_SIZE, useMail } from './mail'

const row = (i, extra = {}) => ({
  id: `m${i}`, from: 'a@x', to: 'b@y', subject: 's', preview: 'p',
  is_read: false, created_at: '2026-01-01T00:00:00Z', ...extra,
})

beforeEach(() => {
  setActivePinia(createPinia())
  vi.resetAllMocks()
})

describe('mail store', () => {
  it('loads a folder and hides "more" on a short page', async () => {
    get.mockResolvedValue({ messages: [row(1), row(2)] })
    const mail = useMail()
    await mail.openFolder('inbox')
    expect(mail.messages).toHaveLength(2)
    expect(mail.more).toBe(false)
  })

  it('pages with the server cursor and never duplicates overlapping rows', async () => {
    const page = Array.from({ length: PAGE_SIZE }, (_, i) => row(i))
    get.mockResolvedValueOnce({ messages: page, next: 'c1' })
    const mail = useMail()
    await mail.openFolder('inbox')
    expect(mail.more).toBe(true)
    get.mockResolvedValueOnce({ messages: page.slice(-2), next: '' })
    await mail.loadMore()
    expect(get).toHaveBeenLastCalledWith(expect.stringContaining('cursor=c1'))
    expect(mail.messages).toHaveLength(PAGE_SIZE)
    expect(mail.more).toBe(false)
  })

  it('opening an unread inbox message marks it read and lowers the badge', async () => {
    get.mockImplementation(async (p) => {
      if (p === '/folders') return { folders: [{ name: 'inbox', unread: 2 }, { name: 'sent' }] }
      if (p.startsWith('/messages?')) return { messages: [row(1), row(2)] }
      if (p === '/messages/m1') return { ...row(1), folder: 'inbox', body: 'hi' }
    })
    post.mockResolvedValue({})
    const mail = useMail()
    await mail.loadFolders()
    await mail.openFolder('inbox')
    await mail.openMessage('m1')
    expect(post).toHaveBeenCalledWith('/messages/m1/read', { read: true })
    expect(mail.messages[0].is_read).toBe(true)
    expect(mail.folders[0].unread).toBe(1)
  })

  it('opening a sent message loads its delivery status', async () => {
    get.mockImplementation(async (p) => {
      if (p === '/messages/s1') return { ...row(1, { id: 's1' }), folder: 'sent', body: 'x' }
      if (p === '/messages/s1/delivery') return { deliveries: [{ peer: 'p', status: 'sent' }] }
    })
    const mail = useMail()
    await mail.openMessage('s1')
    expect(mail.delivery[0].status).toBe('sent')
    expect(post).not.toHaveBeenCalled()
  })

  it('remove deletes and clears the selection', async () => {
    get.mockResolvedValue({ messages: [row(1), row(2)] })
    api.mockResolvedValue(null)
    const mail = useMail()
    await mail.openFolder('inbox')
    mail.selected = row(1)
    await mail.remove('m1')
    expect(api).toHaveBeenCalledWith('DELETE', '/messages/m1')
    expect(mail.messages.map((m) => m.id)).toEqual(['m2'])
    expect(mail.selected).toBeNull()
  })

  it('send posts the payload and returns the new id', async () => {
    post.mockResolvedValue({ id: 'new' })
    const id = await useMail().send({ to: 'bob@x.com', subject: 's', body: 'b' })
    expect(post).toHaveBeenCalledWith('/messages', { to: 'bob@x.com', subject: 's', body: 'b' })
    expect(id).toBe('new')
  })
})

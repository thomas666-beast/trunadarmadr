import { defineStore } from 'pinia'
import { api, get, post, upload } from '../api'
import { errorText } from '../i18n/errors'
import { normalizeDelivery, normalizeFolders } from '../mail/normalize'

export const PAGE_SIZE = 30
const enc = encodeURIComponent

export const useMail = defineStore('mail', {
  state: () => ({
    folders: [],
    folder: 'inbox',
    messages: [],
    more: false,
    cursor: '',
    loading: false,
    error: '',
    selected: null,
    delivery: null,
    deliveryError: '',
  }),
  actions: {
    async loadFolders() {
      try {
        this.folders = normalizeFolders(await get('/folders'))
      } catch {
        this.folders = normalizeFolders(null)
      }
    },

    async openFolder(name) {
      this.folder = name
      this.selected = null
      this.delivery = null
      this.messages = []
      this.more = false
      this.cursor = ''
      await this.fetchPage(true)
    },

    async fetchPage(replace) {
      const folder = this.folder
      this.loading = true
      this.error = ''
      try {
        const after = !replace && this.cursor ? `&cursor=${enc(this.cursor)}` : ''
        const d = await get(`/messages?folder=${enc(folder)}&limit=${PAGE_SIZE}${after}`)
        if (folder !== this.folder) return
        const rows = d?.messages ?? []
        const seen = new Set(this.messages.map((m) => m.id))
        const fresh = rows.filter((m) => !seen.has(m.id))
        this.messages = replace ? rows : [...this.messages, ...fresh]
        this.cursor = d?.next ?? ''
        this.more = this.cursor !== ''
      } catch (e) {
        if (folder === this.folder) this.error = errorText(e)
      } finally {
        if (folder === this.folder) this.loading = false
      }
    },

    loadMore() {
      if (!this.cursor || this.loading) return Promise.resolve()
      return this.fetchPage(false)
    },

    // Background poll: adds new rows and updates existing ones (read state, status).
    async refresh() {
      if (this.loading) return
      const folder = this.folder
      try {
        const d = await get(`/messages?folder=${enc(folder)}&limit=${PAGE_SIZE}`)
        if (folder !== this.folder) return
        const byId = new Map((d?.messages ?? []).map((m) => [m.id, m]))
        const seen = new Set(this.messages.map((m) => m.id))
        const updated = this.messages.map((m) => (byId.has(m.id) ? { ...m, ...byId.get(m.id) } : m))
        const fresh = [...byId.values()].filter((m) => !seen.has(m.id))
        this.messages = [...fresh, ...updated]
        if (this.selected && byId.has(this.selected.id)) {
          Object.assign(this.selected, byId.get(this.selected.id))
        }
        if (this.selected?.folder === 'sent') await this.loadDelivery(this.selected.id)
        await this.loadFolders()
      } catch {
        // background poll: ignore transient errors; a 401 is handled globally
      }
    },

    async openMessage(id) {
      this.error = ''
      this.delivery = null
      this.deliveryError = ''
      try {
        const m = await get(`/messages/${id}`)
        this.selected = m
        if (m.folder === 'inbox' && !m.is_read) {
          await post(`/messages/${id}/read`, { read: true })
          m.is_read = true
          const row = this.messages.find((x) => x.id === id)
          if (row) row.is_read = true
          const f = this.folders.find((x) => x.name === 'inbox')
          if (f && f.unread > 0) f.unread -= 1
        }
        if (m.folder === 'sent') await this.loadDelivery(id)
      } catch (e) {
        this.error = errorText(e)
      }
    },

    async loadDelivery(id) {
      try {
        const d = normalizeDelivery(await get(`/messages/${id}/delivery`))
        if (this.selected?.id === id) this.delivery = d
      } catch (e) {
        if (this.selected?.id === id) this.deliveryError = errorText(e)
      }
    },

    async remove(id) {
      await api('DELETE', `/messages/${id}`)
      this.messages = this.messages.filter((m) => m.id !== id)
      if (this.selected?.id === id) this.selected = null
      await this.loadFolders()
    },

    async send({ to, subject, body, draftId }) {
      const payload = { to, subject, body }
      if (draftId) payload.draft_id = draftId
      const r = await post('/messages', payload)
      return r.id
    },

    // Creates the draft on the first call, then updates it. Returns the draft id.
    async saveDraft({ id, to, subject, body }) {
      if (!id) return (await post('/drafts', { to, subject, body })).id
      await api('PUT', `/drafts/${enc(id)}`, { to, subject, body })
      return id
    },

    async discardDraft(id) {
      await api('DELETE', `/messages/${enc(id)}`)
    },

    uploadAttachment(draftId, file) {
      return upload(`/drafts/${enc(draftId)}/attachments`, file)
    },

    async removeAttachment(draftId, id) {
      await api('DELETE', `/drafts/${enc(draftId)}/attachments/${enc(id)}`)
    },

    // Called when the compose dialog closes: refresh counts and the open folder.
    async afterCompose() {
      await this.loadFolders()
      if (this.folder === 'drafts') {
        await this.fetchPage(true)
        this.selected = null // the open draft may just have been edited or discarded
      } else {
        await this.refresh()
      }
    },
  },
})

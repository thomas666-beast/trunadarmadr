import { defineStore } from 'pinia'
import { get, post, put } from '../api'

const hostPath = (h) => encodeURIComponent(h).replace(/%3A/gi, ':')
const userPath = (n) => encodeURIComponent(n)

export const useAdmin = defineStore('admin', {
  state: () => ({ stats: null, peers: [], users: [] }),
  getters: {
    waiting: (s) => s.peers.filter((p) => p.actions?.includes('accept')),
  },
  actions: {
    async loadStats() {
      this.stats = await get('/admin/stats')
    },

    async loadPeers() {
      const d = await get('/admin/peers')
      this.peers = d?.peers ?? []
    },
    async requestPeer(host, expectedFingerprint = '') {
      try {
        await post('/admin/peers', { host, expected_fingerprint: expectedFingerprint })
      } finally {
        await this.loadPeers().catch(() => {})
      }
    },
    async peerAction(host, action) {
      try {
        return await post(`/admin/peers/${hostPath(host)}/${action}`)
      } finally {
        await this.loadPeers().catch(() => {})
      }
    },
    async setQuota(host, perHour) {
      await put(`/admin/peers/${hostPath(host)}/quota`, { per_hour: perHour })
      await this.loadPeers()
    },

    async loadUsers() {
      const d = await get('/admin/users')
      this.users = d?.users ?? []
    },
    async createUser(username, password, role) {
      try {
        await post('/admin/users', { username, password, role })
      } finally {
        await this.loadUsers().catch(() => {})
      }
    },
    async setUserActive(name, active) {
      try {
        await post(`/admin/users/${userPath(name)}/${active ? 'enable' : 'disable'}`)
      } finally {
        await this.loadUsers().catch(() => {})
      }
    },
    async resetPassword(name, password) {
      await post(`/admin/users/${userPath(name)}/password`, { password })
    },

    async loadAudit({ action = '', peer = '', limit = 50, offset = 0 } = {}) {
      const q = new URLSearchParams({ limit: String(limit), offset: String(offset) })
      if (action) q.set('action', action)
      if (peer) q.set('peer', peer)
      const d = await get(`/admin/audit?${q}`)
      return d?.entries ?? []
    },
  },
})

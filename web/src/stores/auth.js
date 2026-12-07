import { defineStore } from 'pinia'
import { useAdmin } from './admin'
import { useMail } from './mail'
import { ApiError, get, post, setCsrf } from '../api'

export const useAuth = defineStore('auth', {
  state: () => ({ user: null, ready: false }),
  getters: {
    isAdmin: (s) => s.user?.role === 'admin',
  },
  actions: {
    _set(data) {
      this.user = data ? { username: data.username, role: data.role, address: data.address } : null
      setCsrf(data?.csrf)
      if (!data) {
        useMail().$reset()
        useAdmin().$reset()
      }
    },
    async init() {
      if (this.ready) return
      try {
        this._set(await get('/me'))
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 401)) console.error(e)
        this._set(null)
      }
      this.ready = true
    },
    async login(username, password) {
      this._set(await post('/login', { username, password }))
    },
    async logout() {
      try { await post('/logout') } finally { this._set(null) }
    },
  },
})

import { describe, expect, it } from 'vitest'
import { guard } from './router'

const user = { user: { username: 'a', role: 'user' }, isAdmin: false }
const admin = { user: { username: 'r', role: 'admin' }, isAdmin: true }
const anon = { user: null, isAdmin: false }
const to = (name, fullPath, meta = {}) => ({ name, fullPath, meta })

describe('route guard', () => {
  it('sends anonymous users to login and remembers the target', () => {
    expect(guard(anon)(to('admin', '/admin', { auth: true, admin: true })))
      .toEqual({ name: 'login', query: { redirect: '/admin' } })
    expect(guard(anon)(to('mail', '/', { auth: true }))).toEqual({ name: 'login', query: {} })
  })
  it('keeps non-admins out of /admin', () => {
    expect(guard(user)(to('admin', '/admin', { auth: true, admin: true }))).toEqual({ name: 'mail' })
    expect(guard(admin)(to('admin', '/admin', { auth: true, admin: true }))).toBeUndefined()
  })
  it('skips the login page when already signed in', () => {
    expect(guard(user)(to('login', '/login'))).toEqual({ name: 'mail' })
  })
})

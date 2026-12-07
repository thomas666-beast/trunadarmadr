import { createRouter, createWebHistory } from 'vue-router'
import { useAuth } from './stores/auth'
import LoginView from './views/LoginView.vue'
import MailView from './views/MailView.vue'

export const routes = [
  { path: '/login', name: 'login', component: LoginView },
  { path: '/', name: 'mail', component: MailView, meta: { auth: true } },
  {
    path: '/admin',
    component: () => import('./views/AdminLayout.vue'),
    meta: { auth: true, admin: true },
    children: [
      { path: '', name: 'admin', redirect: { name: 'admin-overview' } },
      { path: 'overview', name: 'admin-overview', component: () => import('./views/AdminOverview.vue') },
      { path: 'peers', name: 'admin-peers', component: () => import('./views/AdminPeers.vue') },
      { path: 'users', name: 'admin-users', component: () => import('./views/AdminUsers.vue') },
      { path: 'audit', name: 'admin-audit', component: () => import('./views/AdminAudit.vue') },
    ],
  },
  { path: '/:rest(.*)*', redirect: '/' },
]

export function guard(auth) {
  return (to) => {
    if (to.meta.auth && !auth.user) {
      return { name: 'login', query: to.fullPath === '/' ? {} : { redirect: to.fullPath } }
    }
    if (to.name === 'login' && auth.user) return { name: 'mail' }
    if (to.meta.admin && !auth.isAdmin) return { name: 'mail' }
  }
}

export default function makeRouter() {
  const router = createRouter({ history: createWebHistory(), routes })
  router.beforeEach(async (to) => {
    const auth = useAuth()
    await auth.init()
    return guard(auth)(to)
  })
  return router
}

import './theme'
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import makeRouter from './router'
import { useAuth } from './stores/auth'
import { setUnauthorizedHandler } from './api'
import { i18n, initialLocale, setLocale } from './i18n'
import './style.css'
import './geek.css'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)
app.use(i18n)
const router = makeRouter()
app.use(router)

setUnauthorizedHandler(() => {
  const auth = useAuth(pinia)
  if (auth.user) {
    auth._set(null)
    router.push({ name: 'login', query: { redirect: router.currentRoute.value.fullPath } })
  }
})

setLocale(initialLocale()).finally(() => app.mount('#app'))

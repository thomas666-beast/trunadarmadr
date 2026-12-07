<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../stores/auth'
import { ApiError } from '../api'
import { errorText } from '../i18n/errors'
import LocaleSwitcher from '../components/LocaleSwitcher.vue'
import ThemeToggle from '../components/ThemeToggle.vue'

const { t } = useI18n()
const auth = useAuth()
const route = useRoute()
const router = useRouter()
const username = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

function safeTarget(target) {
  return typeof target === 'string' && target.startsWith('/') && !target.startsWith('//') ? target : '/'
}

async function submit() {
  error.value = ''
  busy.value = true
  try {
    await auth.login(username.value.trim(), password.value)
    router.replace(safeTarget(route.query.redirect))
  } catch (e) {
    error.value = e instanceof ApiError && e.status === 401 ? t('login.wrong') : errorText(e)
  } finally {
    busy.value = false
    password.value = ''
  }
}
</script>

<template>
  <div class="corner"><ThemeToggle /><LocaleSwitcher /></div>
  <main class="center">
    <form class="card" @submit.prevent="submit">
      <h1>Trúnaðarmaðr</h1>
      <label>{{ $t('login.username') }}
        <input v-model="username" autocomplete="username" autofocus required />
      </label>
      <label>{{ $t('login.password') }}
        <input v-model="password" type="password" autocomplete="current-password" required />
      </label>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <button :disabled="busy">{{ busy ? $t('login.busy') : $t('login.submit') }}</button>
    </form>
  </main>
</template>

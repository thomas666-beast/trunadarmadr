<script setup>
import { useRouter } from 'vue-router'
import { useAuth } from '../stores/auth'
import LocaleSwitcher from '../components/LocaleSwitcher.vue'
import ThemeToggle from '../components/ThemeToggle.vue'

const auth = useAuth()
const router = useRouter()

async function logout() {
  await auth.logout()
  router.replace({ name: 'login' })
}
</script>

<template>
  <header class="bar">
    <strong>{{ $t('admin.title') }}</strong>
    <nav class="tabs">
      <RouterLink :to="{ name: 'admin-overview' }">{{ $t('admin.nav.overview') }}</RouterLink>
      <RouterLink :to="{ name: 'admin-peers' }">{{ $t('admin.nav.peers') }}</RouterLink>
      <RouterLink :to="{ name: 'admin-users' }">{{ $t('admin.nav.users') }}</RouterLink>
      <RouterLink :to="{ name: 'admin-audit' }">{{ $t('admin.nav.audit') }}</RouterLink>
    </nav>
    <span class="grow"></span>
    <span>{{ auth.user.username }}</span>
    <RouterLink to="/">{{ $t('common.mailbox') }}</RouterLink>
    <ThemeToggle />
    <LocaleSwitcher />
    <button class="secondary" @click="logout">{{ $t('common.signOut') }}</button>
  </header>
  <RouterView />
</template>

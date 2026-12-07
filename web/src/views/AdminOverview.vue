<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { useAdmin } from '../stores/admin'
import { errorText } from '../i18n/errors'
import { labelFor } from '../i18n/labels'

const admin = useAdmin()
const error = ref('')
let timer

async function load() {
  try {
    await Promise.all([admin.loadStats(), admin.loadPeers()])
    error.value = ''
  } catch (e) {
    error.value = errorText(e)
  }
}

onMounted(() => { load(); timer = setInterval(load, 10000) })
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <main class="page">
    <h2>{{ $t('admin.overview.title') }}</h2>
    <p v-if="error" class="error" role="alert">{{ error }}</p>

    <div v-if="admin.waiting.length" class="banner">
      {{ $t('admin.overview.waiting', { n: admin.waiting.length }, admin.waiting.length) }}
      <RouterLink :to="{ name: 'admin-peers' }">{{ $t('admin.overview.review') }}</RouterLink>
    </div>

    <div v-if="admin.stats" class="cards">
      <section class="stat">
        <h3>{{ $t('admin.overview.peers') }}</h3>
        <ul>
          <li v-for="(n, state) in admin.stats.peers_by_state" :key="state">
            {{ labelFor('admin.peers.state', state) }}: <strong>{{ n }}</strong>
          </li>
          <li v-if="!Object.keys(admin.stats.peers_by_state).length">{{ $t('admin.overview.none') }}</li>
        </ul>
      </section>
      <section class="stat">
        <h3>{{ $t('admin.overview.outbox') }}</h3>
        <ul>
          <li v-for="(n, status) in admin.stats.outbox_by_status" :key="status">
            {{ labelFor('delivery.status', status) }}: <strong>{{ n }}</strong>
          </li>
          <li v-if="!Object.keys(admin.stats.outbox_by_status).length">{{ $t('admin.overview.none') }}</li>
        </ul>
      </section>
      <section class="stat">
        <h3>{{ $t('admin.overview.users') }}</h3>
        <p class="num">{{ $t('admin.overview.usersValue', { active: admin.stats.active_users, total: admin.stats.users }) }}</p>
      </section>
      <section class="stat">
        <h3>{{ $t('admin.overview.messages') }}</h3>
        <p class="num">{{ admin.stats.messages }}</p>
      </section>
      <section class="stat">
        <h3>{{ $t('admin.overview.inbound') }}</h3>
        <p class="num">{{ admin.stats.inbound_last_hour }}</p>
      </section>
    </div>
  </main>
</template>

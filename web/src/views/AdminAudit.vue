<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useAdmin } from '../stores/admin'
import { errorText } from '../i18n/errors'
import { labelFor } from '../i18n/labels'
import { formatDate, i18n } from '../i18n'

const PAGE = 50
const admin = useAdmin()

const entries = ref([])
const page = ref(0)
const hasNext = ref(false)
const loading = ref(false)
const error = ref('')
const fAction = ref('')
const fPeer = ref('')
const applied = reactive({ action: '', peer: '' })
const knownActions = Object.keys(i18n.global.getLocaleMessage('en').admin.audit.action)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const rows = await admin.loadAudit({
      action: applied.action,
      peer: applied.peer,
      limit: PAGE + 1,
      offset: page.value * PAGE,
    })
    hasNext.value = rows.length > PAGE
    entries.value = rows.slice(0, PAGE)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loading.value = false
  }
}

function apply() {
  applied.action = fAction.value.trim()
  applied.peer = fPeer.value.trim()
  page.value = 0
  load()
}

function clearFilters() {
  fAction.value = ''
  fPeer.value = ''
  apply()
}

function go(delta) {
  page.value = Math.max(0, page.value + delta)
  load()
}

onMounted(load)
</script>

<template>
  <main class="page">
    <h2>{{ $t('admin.audit.title') }}</h2>

    <form class="filters" @submit.prevent="apply">
      <label>{{ $t('admin.audit.filter.action') }}
        <input v-model="fAction" list="audit-actions" autocomplete="off" spellcheck="false" />
        <datalist id="audit-actions">
          <option v-for="a in knownActions" :key="a" :value="a">{{ labelFor('admin.audit.action', a) }}</option>
        </datalist>
      </label>
      <label>{{ $t('admin.audit.filter.peer') }}
        <input v-model="fPeer" autocomplete="off" spellcheck="false" />
      </label>
      <button>{{ $t('admin.audit.filter.apply') }}</button>
      <button type="button" class="secondary" @click="clearFilters">{{ $t('admin.audit.filter.clear') }}</button>
      <button type="button" class="secondary" :disabled="loading" @click="load">{{ $t('admin.audit.refresh') }}</button>
    </form>

    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="!entries.length && !loading && !error" class="empty">{{ $t('admin.audit.empty') }}</p>

    <table v-if="entries.length" class="table">
      <thead>
        <tr>
          <th>{{ $t('admin.audit.col.time') }}</th>
          <th>{{ $t('admin.audit.col.actor') }}</th>
          <th>{{ $t('admin.audit.col.action') }}</th>
          <th>{{ $t('admin.audit.col.peer') }}</th>
          <th>{{ $t('admin.audit.col.detail') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="e in entries" :key="e.id">
          <td>{{ formatDate(e.at, { dateStyle: 'medium', timeStyle: 'medium' }) }}</td>
          <td class="fp">{{ e.actor }}</td>
          <td>{{ labelFor('admin.audit.action', e.action) }}</td>
          <td class="fp">{{ e.peer }}</td>
          <td class="detail">{{ e.detail }}</td>
        </tr>
      </tbody>
    </table>

    <div class="pager">
      <button class="secondary" :disabled="page === 0 || loading" @click="go(-1)">{{ $t('admin.audit.newer') }}</button>
      <span>{{ $t('admin.audit.page', { n: page + 1 }) }}</span>
      <button class="secondary" :disabled="!hasNext || loading" @click="go(1)">{{ $t('admin.audit.older') }}</button>
    </div>
  </main>
</template>

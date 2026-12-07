<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAdmin } from '../stores/admin'
import { errorText } from '../i18n/errors'
import { labelFor } from '../i18n/labels'
import { formatDate } from '../i18n'
import { formatFingerprint, isValidHost, normalizeFingerprint } from '../admin/validate'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import AcceptPeerDialog from '../components/AcceptPeerDialog.vue'

const { t } = useI18n()
const admin = useAdmin()

const ORDER = ['accept', 'resend', 'reject', 'request', 'revoke']
const notice = ref('')
const warning = ref('')
const error = ref('')
const busy = ref('')
const pending = ref(null)
const editing = ref(null)

const addHost = ref('')
const addFp = ref('')
const addTouched = ref(false)
const adding = ref(false)
const hostOk = computed(() => isValidHost(addHost.value))
const fpOk = computed(() => !addFp.value.trim() || normalizeFingerprint(addFp.value) !== null)

let timer
const actionsOf = (p) => ORDER.filter((a) => p.actions?.includes(a))
const clear = () => { notice.value = ''; warning.value = ''; error.value = '' }
const fail = (e) => { clear(); error.value = errorText(e) }

async function load() {
  try { await admin.loadPeers() } catch (e) { fail(e) }
}

async function submitAdd() {
  addTouched.value = true
  if (!hostOk.value || !fpOk.value) return
  adding.value = true
  const host = addHost.value.trim()
  try {
    await admin.requestPeer(host, normalizeFingerprint(addFp.value) ?? '')
    clear()
    notice.value = t('admin.peers.add.sent', { host })
    addHost.value = ''
    addFp.value = ''
    addTouched.value = false
  } catch (e) {
    fail(e)
  } finally {
    adding.value = false
  }
}

async function run(peer, action) {
  busy.value = peer.host
  try {
    if (action === 'request') {
      await admin.requestPeer(peer.host, peer.expected_fingerprint || '')
      clear()
      notice.value = t('admin.peers.add.sent', { host: peer.host })
    } else {
      const r = await admin.peerAction(peer.host, action)
      clear()
      const key = { accept: 'accepted', reject: 'rejected', revoke: 'revoked', resend: 'resent' }[action]
      notice.value = t(`admin.peers.done.${key}`, { host: peer.host })
      if (r?.warning) warning.value = t('admin.peers.done.revokedWarning', { detail: r.warning })
    }
  } catch (e) {
    fail(e)
  } finally {
    busy.value = ''
    pending.value = null
  }
}

function choose(peer, action) {
  if (['accept', 'reject', 'revoke'].includes(action)) pending.value = { action, peer }
  else run(peer, action)
}

function startEdit(peer) {
  editing.value = { host: peer.host, value: String(peer.quota_per_hour || 0), error: '' }
}

async function saveEdit() {
  const n = Number(editing.value.value)
  if (!Number.isInteger(n) || n < 0 || n > 1000000) {
    editing.value.error = t('admin.peers.limit.invalid')
    return
  }
  try {
    await admin.setQuota(editing.value.host, n)
    clear()
    notice.value = t('admin.peers.limit.saved', { host: editing.value.host })
    editing.value = null
  } catch (e) {
    editing.value.error = errorText(e)
  }
}

onMounted(() => { load(); timer = setInterval(load, 10000) })
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <main class="page">
    <h2>{{ $t('admin.peers.title') }}</h2>
    <p v-if="notice" class="notice" role="status">{{ notice }}</p>
    <p v-if="warning" class="warn" role="status">{{ warning }}</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>

    <p v-if="!admin.peers.length" class="empty">{{ $t('admin.peers.empty') }}</p>
    <table v-else class="table">
      <thead>
        <tr>
          <th>{{ $t('admin.peers.col.host') }}</th>
          <th>{{ $t('admin.peers.col.state') }}</th>
          <th>{{ $t('admin.peers.col.fingerprint') }}</th>
          <th>{{ $t('admin.peers.col.expires') }}</th>
          <th>{{ $t('admin.peers.col.limit') }}</th>
          <th>{{ $t('admin.peers.col.actions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="p in admin.peers" :key="p.host">
          <td>{{ p.host }}</td>
          <td><span class="pill" :class="'st-' + p.state">{{ labelFor('admin.peers.state', p.state) }}</span></td>
          <td class="fp">{{ formatFingerprint(p.fingerprint) }}</td>
          <td>{{ p.expires_at ? formatDate(p.expires_at, { dateStyle: 'medium' }) : '—' }}</td>
          <td>
            <template v-if="editing && editing.host === p.host">
              <form class="inline" @submit.prevent="saveEdit">
                <input v-model="editing.value" inputmode="numeric" :aria-label="$t('admin.peers.limit.label')" size="8" />
                <button>{{ $t('common.save') }}</button>
                <button type="button" class="secondary" @click="editing = null">{{ $t('common.cancel') }}</button>
              </form>
              <small v-if="editing.error" class="error">{{ editing.error }}</small>
            </template>
            <template v-else>
              {{ p.quota_per_hour ? $t('admin.peers.limit.perHour', { n: p.quota_per_hour }) : $t('admin.peers.limit.default') }}
              <button v-if="p.state === 'active'" class="link" @click="startEdit(p)">{{ $t('admin.peers.action.setLimit') }}</button>
            </template>
          </td>
          <td class="row-actions">
            <button
              v-for="a in actionsOf(p)"
              :key="a"
              :class="a === 'revoke' || a === 'reject' ? 'danger' : a === 'accept' ? '' : 'secondary'"
              :disabled="busy === p.host"
              @click="choose(p, a)"
            >{{ $t('admin.peers.action.' + a) }}</button>
          </td>
        </tr>
      </tbody>
    </table>

    <form class="panel" @submit.prevent="submitAdd">
      <h3>{{ $t('admin.peers.add.title') }}</h3>
      <label>{{ $t('admin.peers.add.host') }}
        <input v-model="addHost" :placeholder="$t('admin.peers.add.hostPlaceholder')" autocomplete="off" spellcheck="false" />
        <small v-if="addTouched && !hostOk" class="error">{{ $t('admin.peers.add.badHost') }}</small>
      </label>
      <label>{{ $t('admin.peers.add.fingerprint') }}
        <input v-model="addFp" class="fp" autocomplete="off" spellcheck="false" />
        <small>{{ $t('admin.peers.add.fingerprintHint') }}</small>
        <small v-if="addTouched && !fpOk" class="error">{{ $t('admin.peers.add.badFingerprint') }}</small>
      </label>
      <div class="actions">
        <button :disabled="adding">{{ adding ? $t('admin.peers.add.busy') : $t('admin.peers.add.submit') }}</button>
      </div>
    </form>

    <AcceptPeerDialog
      v-if="pending?.action === 'accept'"
      :peer="pending.peer"
      :busy="busy === pending.peer.host"
      @confirm="run(pending.peer, 'accept')"
      @cancel="pending = null"
    />
    <ConfirmDialog
      v-else-if="pending?.action === 'reject'"
      :title="$t('admin.peers.confirmReject.title', { host: pending.peer.host })"
      :message="$t('admin.peers.confirmReject.message')"
      :confirm-label="$t('admin.peers.action.reject')"
      danger
      :busy="busy === pending.peer.host"
      @confirm="run(pending.peer, 'reject')"
      @cancel="pending = null"
    />
    <ConfirmDialog
      v-else-if="pending?.action === 'revoke'"
      :title="$t('admin.peers.confirmRevoke.title', { host: pending.peer.host })"
      :message="$t('admin.peers.confirmRevoke.message')"
      :confirm-label="$t('admin.peers.action.revoke')"
      danger
      :busy="busy === pending.peer.host"
      @confirm="run(pending.peer, 'revoke')"
      @cancel="pending = null"
    />
  </main>
</template>

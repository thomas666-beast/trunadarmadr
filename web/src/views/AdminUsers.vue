<script setup>
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAdmin } from '../stores/admin'
import { useAuth } from '../stores/auth'
import { errorText } from '../i18n/errors'
import { labelFor } from '../i18n/labels'
import { formatDate } from '../i18n'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import PasswordField from '../components/PasswordField.vue'

const { t } = useI18n()
const admin = useAdmin()
const auth = useAuth()

const notice = ref('')
const error = ref('')
const busy = ref('')
const pending = ref(null)

const username = ref('')
const password = ref('')
const role = ref('user')
const touched = ref(false)
const creating = ref(false)
const resetPw = ref('')

const clear = () => { notice.value = ''; error.value = '' }
const fail = (e) => { clear(); error.value = errorText(e) }
const isSelf = (u) => u.username === auth.user.username

async function load() {
  try { await admin.loadUsers() } catch (e) { fail(e) }
}

async function create() {
  touched.value = true
  if (!username.value.trim() || !password.value) return
  creating.value = true
  const name = username.value.trim()
  try {
    await admin.createUser(name, password.value, role.value)
    clear()
    notice.value = t('admin.users.done.created', { name })
    username.value = ''
    password.value = ''
    role.value = 'user'
    touched.value = false
  } catch (e) {
    fail(e)
  } finally {
    creating.value = false
  }
}

async function setActive(u, active) {
  busy.value = u.username
  try {
    await admin.setUserActive(u.username, active)
    clear()
    notice.value = t(active ? 'admin.users.done.enabled' : 'admin.users.done.disabled', { name: u.username })
  } catch (e) {
    fail(e)
  } finally {
    busy.value = ''
    pending.value = null
  }
}

function startReset(u) {
  resetPw.value = ''
  pending.value = { action: 'reset', user: u }
}

async function doReset() {
  const u = pending.value.user
  busy.value = u.username
  try {
    await admin.resetPassword(u.username, resetPw.value)
    clear()
    notice.value = t('admin.users.done.reset', { name: u.username })
    pending.value = null
  } catch (e) {
    fail(e)
  } finally {
    busy.value = ''
    resetPw.value = ''
  }
}

onMounted(load)
</script>

<template>
  <main class="page">
    <h2>{{ $t('admin.users.title') }}</h2>
    <p v-if="notice" class="notice" role="status">{{ notice }}</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>

    <p v-if="!admin.users.length" class="empty">{{ $t('admin.users.empty') }}</p>
    <table v-else class="table">
      <thead>
        <tr>
          <th>{{ $t('admin.users.col.username') }}</th>
          <th>{{ $t('admin.users.col.role') }}</th>
          <th>{{ $t('admin.users.col.status') }}</th>
          <th>{{ $t('admin.users.col.created') }}</th>
          <th>{{ $t('admin.users.col.actions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="u in admin.users" :key="u.username">
          <td>{{ u.username }} <small v-if="isSelf(u)">({{ $t('admin.users.you') }})</small></td>
          <td>{{ labelFor('roles', u.role) }}</td>
          <td>
            <span class="pill" :class="u.is_active ? 'st-active' : 'st-revoked'">
              {{ u.is_active ? $t('admin.users.status.active') : $t('admin.users.status.disabled') }}
            </span>
          </td>
          <td>{{ formatDate(u.created_at, { dateStyle: 'medium' }) }}</td>
          <td class="row-actions">
            <button class="secondary" :disabled="busy === u.username" @click="startReset(u)">
              {{ $t('admin.users.action.resetPassword') }}
            </button>
            <button
              v-if="u.is_active && !isSelf(u)"
              class="danger"
              :disabled="busy === u.username"
              @click="pending = { action: 'disable', user: u }"
            >{{ $t('admin.users.action.disable') }}</button>
            <button v-if="!u.is_active" :disabled="busy === u.username" @click="setActive(u, true)">
              {{ $t('admin.users.action.enable') }}
            </button>
          </td>
        </tr>
      </tbody>
    </table>

    <form class="panel" @submit.prevent="create">
      <h3>{{ $t('admin.users.add.title') }}</h3>
      <label>{{ $t('admin.users.add.username') }}
        <input v-model="username" autocomplete="off" spellcheck="false" />
      </label>
      <PasswordField v-model="password" :label="$t('admin.users.add.password')" />
      <label>{{ $t('admin.users.add.role') }}
        <select v-model="role">
          <option value="user">{{ $t('roles.user') }}</option>
          <option value="admin">{{ $t('roles.admin') }}</option>
        </select>
      </label>
      <small v-if="touched && (!username.trim() || !password)" class="error">{{ $t('admin.users.add.required') }}</small>
      <div class="actions">
        <button :disabled="creating">{{ creating ? $t('admin.users.add.busy') : $t('admin.users.add.submit') }}</button>
      </div>
    </form>

    <ConfirmDialog
      v-if="pending?.action === 'disable'"
      :title="$t('admin.users.confirmDisable.title', { name: pending.user.username })"
      :message="$t('admin.users.confirmDisable.message')"
      :confirm-label="$t('admin.users.action.disable')"
      danger
      :busy="busy === pending.user.username"
      @confirm="setActive(pending.user, false)"
      @cancel="pending = null"
    />
    <ConfirmDialog
      v-else-if="pending?.action === 'reset'"
      :title="$t('admin.users.reset.title', { name: pending.user.username })"
      :message="$t('admin.users.reset.hint')"
      :confirm-label="$t('admin.users.reset.submit')"
      :disabled="!resetPw"
      :busy="busy === pending.user.username"
      @confirm="doReset"
      @cancel="pending = null"
    >
      <PasswordField v-model="resetPw" :label="$t('admin.users.reset.password')" />
    </ConfirmDialog>
  </main>
</template>

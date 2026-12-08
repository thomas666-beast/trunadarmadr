<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../stores/auth'
import { useMail } from '../stores/mail'
import { errorText } from '../i18n/errors'
import { labelFor } from '../i18n/labels'
import MessageList from '../components/MessageList.vue'
import MessageReader from '../components/MessageReader.vue'
import ComposeDialog from '../components/ComposeDialog.vue'
import LocaleSwitcher from '../components/LocaleSwitcher.vue'
import ThemeToggle from '../components/ThemeToggle.vue'

const { t } = useI18n()
const auth = useAuth()
const mail = useMail()
const router = useRouter()
const compose = ref(null)
let timer

async function logout() {
  await auth.logout()
  mail.$reset()
  router.replace({ name: 'login' })
}

function newMessage() {
  compose.value = { to: '', subject: '', body: '' }
}

function reply() {
  const m = mail.selected
  const quoted = String(m.body).split('\n').map((l) => '> ' + l).join('\n')
  compose.value = {
    to: m.from,
    subject: /^re:/i.test(m.subject) ? m.subject : t('mail.replySubject', { subject: m.subject }),
    body: `\n\n${t('mail.wrote', { from: m.from })}\n${quoted}`,
  }
}

function editDraft() {
  const m = mail.selected
  compose.value = { id: m.id, to: m.to, subject: m.subject, body: m.body, attachments: m.attachments || [] }
}

// In Drafts a click opens the draft for editing; elsewhere it opens the reader.
async function openRow(id) {
  await mail.openMessage(id)
  if (mail.folder === 'drafts' && mail.selected?.id === id) editDraft()
}

async function sent(id) {
  compose.value = null
  await mail.openFolder('sent')
  await mail.openMessage(id)
  await mail.loadFolders()
}

async function remove() {
  if (!confirm(t('mail.confirmDelete'))) return
  try {
    await mail.remove(mail.selected.id)
  } catch (e) {
    mail.error = errorText(e)
  }
}

onMounted(async () => {
  await mail.loadFolders()
  await mail.openFolder('inbox')
  timer = setInterval(() => { if (!document.hidden) mail.refresh() }, 15000)
})
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <header class="bar">
    <strong>Trúnaðarmaðr</strong>
    <span class="grow"></span>
    <span>{{ auth.user.address || auth.user.username }}</span>
    <RouterLink v-if="auth.isAdmin" to="/admin">{{ $t('common.admin') }}</RouterLink>
    <ThemeToggle />
    <LocaleSwitcher />
    <button class="secondary" @click="logout">{{ $t('common.signOut') }}</button>
  </header>

  <div class="mail">
    <nav class="folders">
      <button class="compose" @click="newMessage">{{ $t('mail.newMessage') }}</button>
      <a
        v-for="f in mail.folders"
        :key="f.name"
        href="#"
        :class="{ active: f.name === mail.folder }"
        @click.prevent="mail.openFolder(f.name)"
      >
        {{ labelFor('folders', f.name) }}<span v-if="f.unread" class="badge">{{ f.unread }}</span>
      </a>
    </nav>

    <section class="col list-col">
      <p v-if="mail.error" class="error pad" role="alert">{{ mail.error }}</p>
      <MessageList
        :messages="mail.messages"
        :selected-id="mail.selected?.id"
        :folder="mail.folder"
        :more="mail.more"
        :loading="mail.loading"
        @select="openRow"
        @more="mail.loadMore"
      />
    </section>

    <section class="col reader-col">
      <MessageReader
        v-if="mail.selected"
        :message="mail.selected"
        :delivery="mail.delivery"
        :delivery-error="mail.deliveryError"
        @reply="reply"
        @edit="editDraft"
        @delete="remove"
      />
      <p v-else class="empty pad">{{ $t('mail.select') }}</p>
    </section>
  </div>

  <ComposeDialog v-if="compose" :initial="compose" @close="compose = null" @sent="sent" />
</template>

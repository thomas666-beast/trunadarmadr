<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useMail } from '../stores/mail'
import { ApiError } from '../api'
import { isValidAddress } from '../mail/address'
import { formatSize } from '../mail/size'
import { errorText } from '../i18n/errors'

const AUTOSAVE_MS = 1500
const MAX_FILES = 5
const MAX_TOTAL = 5 * 1024 * 1024 // mirrors the server limit; the server enforces it too

const props = defineProps({ initial: { type: Object, required: true } })
const emit = defineEmits(['close', 'sent'])
const mail = useMail()

const to = ref(props.initial.to)
const subject = ref(props.initial.subject)
const body = ref(props.initial.body)
const error = ref('')
const busy = ref(false)
const touched = ref(false)
const addressOk = computed(() => isValidAddress(to.value))

const draftId = ref(props.initial.id || '')
const attachments = ref([...(props.initial.attachments || [])])
const uploading = ref(0)
const picker = ref(null)
const saveState = ref('')
let timer = null
let chain = Promise.resolve()
let finished = false
let warned = false

const snapshot = () => JSON.stringify([to.value, subject.value, body.value])
const blank = () => !to.value.trim() && !subject.value.trim() && !body.value.trim()
let lastSaved = snapshot()

// Saves run one after another, so the first save always finishes (and gives
// us the draft id) before the next one starts.
function save() {
  chain = chain.then(async () => {
    if (finished || busy.value) return
    const snap = snapshot()
    if (snap === lastSaved) return
    if (blank() && !draftId.value) {
      lastSaved = snap
      return
    }
    saveState.value = 'saving'
    try {
      draftId.value = await mail.saveDraft({
        id: draftId.value, to: to.value, subject: subject.value, body: body.value,
      })
      lastSaved = snap
      saveState.value = 'saved'
      error.value = ''
    } catch (e) {
      saveState.value = 'error'
      error.value = errorText(e)
    }
  })
  return chain
}

// Files need a draft to live in, even when the fields are still empty.
function ensureDraft() {
  chain = chain.then(async () => {
    if (draftId.value) return
    try {
      draftId.value = await mail.saveDraft({
        id: '', to: to.value, subject: subject.value, body: body.value,
      })
      lastSaved = snapshot()
    } catch (e) {
      error.value = errorText(e)
    }
  })
  return chain
}

watch([to, subject, body], () => {
  clearTimeout(timer)
  timer = setTimeout(save, AUTOSAVE_MS)
})

const total = () => attachments.value.reduce((n, a) => n + a.size, 0)

async function attach(files) {
  error.value = ''
  await ensureDraft()
  if (!draftId.value) return
  for (const f of files) {
    if (attachments.value.length >= MAX_FILES) {
      error.value = errorText(new ApiError(409, '', 'too_many_attachments'))
      break
    }
    if (total() + f.size > MAX_TOTAL) {
      error.value = errorText(new ApiError(413, '', 'attachments_too_large'))
      continue
    }
    uploading.value++
    try {
      attachments.value.push(await mail.uploadAttachment(draftId.value, f))
    } catch (e) {
      error.value = errorText(e)
    } finally {
      uploading.value--
    }
  }
}

function onPick(e) {
  const files = [...e.target.files]
  e.target.value = ''
  attach(files)
}

async function removeFile(a) {
  try {
    await mail.removeAttachment(draftId.value, a.id)
    attachments.value = attachments.value.filter((x) => x.id !== a.id)
  } catch (e) {
    error.value = errorText(e)
  }
}

async function close() {
  clearTimeout(timer)
  await save()
  if (saveState.value === 'error' && !warned) {
    warned = true
    return
  }
  finished = true
  mail.afterCompose()
  emit('close')
}

async function discard() {
  clearTimeout(timer)
  finished = true
  await chain
  if (draftId.value) {
    try {
      await mail.discardDraft(draftId.value)
    } catch (e) {
      finished = false
      error.value = errorText(e)
      return
    }
  }
  mail.afterCompose()
  emit('close')
}

const onKey = (e) => { if (e.key === 'Escape') close() }
onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => {
  window.removeEventListener('keydown', onKey)
  clearTimeout(timer)
})

async function submit() {
  touched.value = true
  error.value = ''
  if (!addressOk.value) return
  clearTimeout(timer)
  await chain
  busy.value = true
  try {
    const id = await mail.send({
      to: to.value.trim(), subject: subject.value, body: body.value, draftId: draftId.value,
    })
    finished = true
    mail.afterCompose()
    emit('sent', id)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="overlay" @click.self="close">
    <form class="dialog" role="dialog" :aria-label="$t('compose.title')" @submit.prevent="submit">
      <h2>{{ $t('compose.title') }}</h2>
      <label>{{ $t('compose.to') }}
        <input v-model="to" :placeholder="$t('compose.toPlaceholder')" autocomplete="off" autofocus />
        <small v-if="touched && !addressOk" class="error">{{ $t('compose.badAddress') }}</small>
      </label>
      <label>{{ $t('compose.subject') }}
        <input v-model="subject" maxlength="200" />
      </label>
      <label>{{ $t('compose.body') }}
        <textarea v-model="body" rows="10"></textarea>
      </label>
      <ul v-if="attachments.length" class="files">
        <li v-for="a in attachments" :key="a.id">
          <span class="fname" :title="a.name">{{ a.name }}</span>
          <span class="fsize">{{ formatSize(a.size) }}</span>
          <button type="button" class="link" :aria-label="$t('compose.removeFile', { name: a.name })" @click="removeFile(a)">×</button>
        </li>
      </ul>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="warned && saveState === 'error'" class="error" role="alert">{{ $t('compose.notSaved') }}</p>
      <input ref="picker" type="file" multiple hidden @change="onPick" />
      <div class="actions">
        <button type="button" class="secondary" :disabled="busy" @click="picker.click()">{{ $t('compose.attach') }}</button>
        <span class="save-state" role="status">
          <template v-if="saveState === 'saving'">{{ $t('compose.saving') }}</template>
          <template v-else-if="saveState === 'saved'">{{ $t('compose.saved') }}</template>
          <template v-else-if="saveState === 'error'">{{ $t('compose.saveFailed') }}</template>
        </span>
        <button type="button" class="secondary" @click="discard">{{ $t('compose.discard') }}</button>
        <button type="button" class="secondary" @click="close">{{ $t('compose.saveClose') }}</button>
        <button :disabled="busy || uploading > 0">{{ busy ? $t('compose.sending') : $t('compose.send') }}</button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.save-state { margin-right: auto; margin-left: .6rem; align-self: center; color: var(--text-3, #888); font-size: .85rem; }
.files { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: .4rem; }
.files li { display: flex; align-items: center; gap: .4rem; padding: .2rem .5rem; max-width: 100%;
  border: 1px solid var(--border, #ccc); border-radius: var(--radius-sm, 4px); }
.fname { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 16rem; }
.fsize { color: var(--text-3, #888); font-size: .8rem; }
</style>

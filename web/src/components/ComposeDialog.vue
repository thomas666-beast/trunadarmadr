<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useMail } from '../stores/mail'
import { isValidAddress } from '../mail/address'
import { errorText } from '../i18n/errors'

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

const onKey = (e) => { if (e.key === 'Escape') emit('close') }
onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => window.removeEventListener('keydown', onKey))

async function submit() {
  touched.value = true
  error.value = ''
  if (!addressOk.value) return
  busy.value = true
  try {
    const id = await mail.send({ to: to.value.trim(), subject: subject.value, body: body.value })
    emit('sent', id)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="overlay" @click.self="$emit('close')">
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
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div class="actions">
        <button type="button" class="secondary" @click="$emit('close')">{{ $t('common.cancel') }}</button>
        <button :disabled="busy">{{ busy ? $t('compose.sending') : $t('compose.send') }}</button>
      </div>
    </form>
  </div>
</template>

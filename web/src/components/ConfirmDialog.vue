<script setup>
import { nextTick, onMounted, onUnmounted, ref } from 'vue'

defineProps({
  title: String,
  message: String,
  confirmLabel: String,
  danger: Boolean,
  busy: Boolean,
  disabled: Boolean,
})
const emit = defineEmits(['confirm', 'cancel'])

const root = ref(null)
let opener = null
const FOCUSABLE = 'button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), a[href], [tabindex]:not([tabindex="-1"])'

function onKey(e) {
  if (e.key === 'Escape') {
    emit('cancel')
    return
  }
  if (e.key !== 'Tab' || !root.value) return
  const items = [...root.value.querySelectorAll(FOCUSABLE)]
  if (!items.length) return
  const first = items[0]
  const last = items[items.length - 1]
  const active = document.activeElement
  if (!root.value.contains(active)) {
    e.preventDefault()
    first.focus()
  } else if (e.shiftKey && active === first) {
    e.preventDefault()
    last.focus()
  } else if (!e.shiftKey && active === last) {
    e.preventDefault()
    first.focus()
  }
}

onMounted(async () => {
  opener = document.activeElement
  window.addEventListener('keydown', onKey)
  await nextTick()
  const el = root.value
  const target = el?.querySelector('input:not([type=checkbox]), select, textarea') ?? el?.querySelector('.actions button')
  target?.focus()
})
onUnmounted(() => {
  window.removeEventListener('keydown', onKey)
  opener?.focus?.()
})
</script>

<template>
  <div class="overlay" @click.self="$emit('cancel')">
    <div ref="root" class="dialog" role="dialog" aria-modal="true" :aria-label="title">
      <h2>{{ title }}</h2>
      <p v-if="message">{{ message }}</p>
      <slot />
      <div class="actions">
        <button class="secondary" @click="$emit('cancel')">{{ $t('common.cancel') }}</button>
        <button :class="{ danger }" :disabled="busy || disabled" @click="$emit('confirm')">
          {{ confirmLabel || $t('common.confirm') }}
        </button>
      </div>
    </div>
  </div>
</template>

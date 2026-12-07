<script setup>
import { onMounted, onUnmounted } from 'vue'

defineProps({
  title: String,
  message: String,
  confirmLabel: String,
  danger: Boolean,
  busy: Boolean,
  disabled: Boolean,
})
const emit = defineEmits(['confirm', 'cancel'])
const onKey = (e) => { if (e.key === 'Escape') emit('cancel') }
onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <div class="overlay" @click.self="$emit('cancel')">
    <div class="dialog" role="dialog" :aria-label="title">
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

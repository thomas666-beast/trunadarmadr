<script setup>
import { formatDate } from '../i18n'
import Avatar from './Avatar.vue'

const props = defineProps({
  messages: { type: Array, required: true },
  selectedId: String,
  folder: String,
  more: Boolean,
  loading: Boolean,
})
defineEmits(['select', 'more'])
const who = (m) => (props.folder === 'sent' || props.folder === 'drafts' ? m.to : m.from)
const fmt = (iso) => formatDate(iso, { dateStyle: 'medium', timeStyle: 'short' })
</script>

<template>
  <ul class="list">
    <li
      v-for="m in messages"
      :key="m.id"
      tabindex="0"
      :class="{ active: m.id === selectedId, unread: folder === 'inbox' && !m.is_read }"
      @click="$emit('select', m.id)"
      @keydown.enter="$emit('select', m.id)"
    >
      <Avatar :address="who(m) || '?'" />
      <div class="msg">
        <div class="row">
          <span class="who">{{ who(m) || $t('compose.noRecipient') }}</span>
          <time>{{ fmt(m.created_at) }}</time>
        </div>
        <div class="subj">{{ m.subject || $t('mail.noSubject') }}</div>
        <div class="prev">{{ m.preview }}</div>
      </div>
    </li>
    <li v-if="!messages.length && !loading" class="empty">{{ $t('mail.empty') }}</li>
    <li v-if="more" class="more">
      <button class="secondary" :disabled="loading" @click="$emit('more')">{{ $t('mail.loadMore') }}</button>
    </li>
  </ul>
</template>

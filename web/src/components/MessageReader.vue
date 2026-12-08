<script setup>
import { formatDate } from '../i18n'
import { labelFor } from '../i18n/labels'
import { hostOf } from '../mail/address'
import Avatar from './Avatar.vue'
import { formatSize } from '../mail/size'

defineProps({
  message: { type: Object, required: true },
  delivery: Array,
  deliveryError: String,
})
defineEmits(['reply', 'delete', 'edit'])
const fmt = (iso) => formatDate(iso, { dateStyle: 'full', timeStyle: 'short' })
</script>

<template>
  <article class="reader">
    <header class="rd-head">
      <h2>{{ message.subject || $t('mail.noSubject') }}</h2>
      <div class="rd-meta">
        <Avatar :address="message.folder === 'drafts' ? (message.to || '?') : message.from" size="lg" />
        <div class="rd-who">
          <div>
            <strong>{{ message.folder === 'drafts' ? (message.to || $t('compose.noRecipient')) : message.from }}</strong>
            <span v-if="hostOf(message.from)" class="chip">{{ hostOf(message.from) }}</span>
          </div>
          <div class="rd-sub">{{ $t('mail.to') }}: {{ message.to }} · {{ fmt(message.created_at) }}</div>
        </div>
      </div>
      <div class="actions">
        <button v-if="message.folder === 'drafts'" @click="$emit('edit')">{{ $t('mail.editDraft') }}</button>
        <button v-if="message.folder === 'inbox'" @click="$emit('reply')">{{ $t('mail.reply') }}</button>
        <button class="danger" @click="$emit('delete')">{{ $t('common.delete') }}</button>
      </div>
    </header>

    <pre class="body">{{ message.body }}</pre>

    <section v-if="message.attachments?.length" class="files-box">
      <h3>{{ $t('mail.attachments') }}</h3>
      <ul class="files">
        <li v-for="a in message.attachments" :key="a.id">
          <a :href="`/api/v1/messages/${message.id}/attachments/${a.id}`" download>{{ a.name }}</a>
          <span class="fsize">{{ formatSize(a.size) }}</span>
        </li>
      </ul>
    </section>

    <section v-if="message.folder === 'sent'" class="delivery">
      <h3>{{ $t('delivery.title') }}</h3>
      <p v-if="deliveryError" class="error">{{ deliveryError }}</p>
      <p v-else-if="delivery === null">{{ $t('delivery.checking') }}</p>
      <p v-else-if="!delivery.length">{{ $t('delivery.none') }}</p>
      <ul v-else>
        <li v-for="(d, i) in delivery" :key="i">
          <span class="pill" :class="'st-' + d.status">{{ labelFor('delivery.status', d.status) }}</span>
          <span v-if="d.peer"> {{ d.peer }}</span>
          <span v-if="d.attempts !== null"> · {{ $t('delivery.attempts', { n: d.attempts }, d.attempts) }}</span>
          <div v-if="d.error" class="error small">{{ d.error }}</div>
        </li>
      </ul>
    </section>
  </article>
</template>

<style scoped>
.files-box { margin-top: 1rem; }
.files { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: .4rem; }
.files li { display: flex; align-items: center; gap: .5rem; padding: .25rem .6rem;
  border: 1px solid var(--border, #ccc); border-radius: var(--radius-sm, 4px); }
.fsize { color: var(--text-3, #888); font-size: .8rem; }
</style>

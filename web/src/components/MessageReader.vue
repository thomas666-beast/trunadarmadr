<script setup>
import { formatDate } from '../i18n'
import { labelFor } from '../i18n/labels'
import { hostOf } from '../mail/address'
import Avatar from './Avatar.vue'

defineProps({
  message: { type: Object, required: true },
  delivery: Array,
  deliveryError: String,
})
defineEmits(['reply', 'delete'])
const fmt = (iso) => formatDate(iso, { dateStyle: 'full', timeStyle: 'short' })
</script>

<template>
  <article class="reader">
    <header class="rd-head">
      <h2>{{ message.subject || $t('mail.noSubject') }}</h2>
      <div class="rd-meta">
        <Avatar :address="message.from" size="lg" />
        <div class="rd-who">
          <div>
            <strong>{{ message.from }}</strong>
            <span v-if="hostOf(message.from)" class="chip">{{ hostOf(message.from) }}</span>
          </div>
          <div class="rd-sub">{{ $t('mail.to') }}: {{ message.to }} · {{ fmt(message.created_at) }}</div>
        </div>
      </div>
      <div class="actions">
        <button v-if="message.folder === 'inbox'" @click="$emit('reply')">{{ $t('mail.reply') }}</button>
        <button class="danger" @click="$emit('delete')">{{ $t('common.delete') }}</button>
      </div>
    </header>

    <pre class="body">{{ message.body }}</pre>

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

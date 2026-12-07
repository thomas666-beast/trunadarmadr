<script setup>
import { useI18n } from 'vue-i18n'
import { available, languageName, setLocale } from '../i18n'

const { locale, t } = useI18n()
</script>

<template>
  <select
    v-if="available.length > 1"
    class="locale"
    :value="locale"
    :aria-label="t('common.language')"
    @change="setLocale($event.target.value)"
  >
    <option v-for="code in available" :key="code" :value="code">{{ languageName(code) }}</option>
  </select>
</template>

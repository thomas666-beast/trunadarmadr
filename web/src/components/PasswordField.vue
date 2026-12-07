<script setup>
import { ref } from 'vue'
import { generatePassword } from '../admin/password'

const model = defineModel({ type: String, default: '' })
defineProps({ label: String })
const visible = ref(false)

function generate() {
  model.value = generatePassword()
  visible.value = true
}
</script>

<template>
  <label>{{ label }}
    <span class="pwrow">
      <input v-model="model" :type="visible ? 'text' : 'password'" autocomplete="new-password" spellcheck="false" />
      <button type="button" class="secondary" @click="visible = !visible">
        {{ visible ? $t('admin.password.hide') : $t('admin.password.show') }}
      </button>
      <button type="button" class="secondary" @click="generate">{{ $t('admin.password.generate') }}</button>
    </span>
  </label>
</template>

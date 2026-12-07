<script setup>
import { computed, ref } from 'vue'
import { fingerprintCheck, formatFingerprint } from '../admin/validate'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps({ peer: { type: Object, required: true }, busy: Boolean })
defineEmits(['confirm', 'cancel'])

const pasted = ref('')
const verified = ref(false)
const check = computed(() => fingerprintCheck(pasted.value, props.peer.fingerprint))
const disabled = computed(() => (check.value === 'empty' ? !verified.value : check.value !== 'match'))
</script>

<template>
  <ConfirmDialog
    :title="$t('admin.peers.accept.title', { host: peer.host })"
    :message="$t('admin.peers.accept.intro')"
    :confirm-label="$t('admin.peers.accept.confirm')"
    :disabled="disabled"
    :busy="busy"
    @confirm="$emit('confirm')"
    @cancel="$emit('cancel')"
  >
    <p class="label">{{ $t('admin.peers.accept.theirs') }}</p>
    <p class="fp big">{{ formatFingerprint(peer.fingerprint) }}</p>

    <label>{{ $t('admin.peers.accept.paste') }}
      <input v-model="pasted" class="fp" autocomplete="off" spellcheck="false" />
    </label>
    <p v-if="check === 'match'" class="ok">{{ $t('admin.peers.accept.match') }}</p>
    <p v-else-if="check === 'mismatch'" class="error" role="alert">{{ $t('admin.peers.accept.mismatch') }}</p>
    <p v-else-if="check === 'invalid'" class="error">{{ $t('admin.peers.accept.invalid') }}</p>

    <label v-if="check === 'empty'" class="check">
      <input v-model="verified" type="checkbox" />
      {{ $t('admin.peers.accept.verified') }}
    </label>
  </ConfirmDialog>
</template>

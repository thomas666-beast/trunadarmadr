<script setup>
import { computed } from 'vue'
import { hue, initials } from '../mail/address'

const props = defineProps({
  address: { type: String, default: '' },
  size: { type: String, default: 'md' },
})
const text = computed(() => initials(props.address))
const style = computed(() => ({ '--h': hue(props.address) }))
</script>

<template>
  <span class="avatar" :class="'av-' + size" :style="style" aria-hidden="true">{{ text }}</span>
</template>

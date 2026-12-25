<script setup lang="ts">
import { ref } from 'vue'
import { t } from '../i18n'
import Button from 'primevue/button'
const props = defineProps<{ value: string }>()
const feedback = ref('')
async function copy() {
  const value = props.value
  try {
    await navigator.clipboard.writeText(value)
    feedback.value = t('Copied')
  } catch {
    feedback.value = t('Select and copy the text manually.')
  }
  setTimeout(() => { feedback.value = '' }, 2500)
}
</script>
<template>
  <div class="zp-row" style="flex-wrap: wrap">
    <code style="overflow-wrap: anywhere; user-select: all">{{ value }}</code>
    <Button text icon="pi pi-copy" :aria-label="t('Copy') + ' ' + value" @click="copy" />
    <small role="status">{{ feedback }}</small>
  </div>
</template>

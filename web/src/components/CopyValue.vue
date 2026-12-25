<script setup lang="ts">
import { ref } from 'vue'
import { t } from '../i18n'
import Button from 'primevue/button'
const props = defineProps<{ value: string; label?: string }>()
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
    <div class="copy-field">
      <small v-if="label">{{ label }}</small>
      <code>{{ value }}</code>
    </div>
    <Button text icon="pi pi-copy" :aria-label="t('Copy') + ' ' + value" @click="copy" />
    <small role="status">{{ feedback }}</small>
  </div>
</template>

<style scoped>
.copy-field {
  display: grid;
  gap: 2px;
  min-width: 0;
  overflow-wrap: anywhere;
}
code { user-select: all }
</style>

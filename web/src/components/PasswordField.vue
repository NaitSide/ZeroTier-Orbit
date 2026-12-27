<script setup lang="ts">
import Password from 'primevue/password'
import { t } from '../i18n'

defineProps<{ inputId: string; autocomplete: 'current-password' | 'new-password' }>()
const value = defineModel<string>({ required: true })
</script>

<template>
  <Password v-model="value" :input-id="inputId" :input-props="{ autocomplete }"
    :prompt-label="t('Enter a password')" :feedback="false" toggle-mask fluid>
    <template #unmaskicon="{ toggleCallback }">
      <button type="button" class="mask-toggle p-password-toggle-mask-icon" :aria-label="t('Show password')" @click="toggleCallback">
        <i class="pi pi-eye" aria-hidden="true" />
      </button>
    </template>
    <template #maskicon="{ toggleCallback }">
      <button type="button" class="mask-toggle p-password-toggle-mask-icon" :aria-label="t('Hide password')" @click="toggleCallback">
        <i class="pi pi-eye-slash" aria-hidden="true" />
      </button>
    </template>
  </Password>
</template>

<style scoped>
.mask-toggle {
  border: 0;
  background: transparent;
  padding: 0;
  cursor: pointer;
  color: var(--zp-text-muted);
}
</style>

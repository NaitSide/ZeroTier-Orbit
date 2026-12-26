<script setup lang="ts">
import { t } from '../i18n'
import AccordionPanel from 'primevue/accordionpanel'
import AccordionHeader from 'primevue/accordionheader'
import AccordionContent from 'primevue/accordioncontent'

defineProps<{ network: Record<string, any> }>()
</script>

<template>
  <AccordionPanel value="raw">
    <AccordionHeader>{{ t('Advanced: raw controller data') }}</AccordionHeader>
    <AccordionContent>
      <p class="zp-page-subtitle" style="margin-top: 0">
        {{ t('Raw data for troubleshooting. May contain secrets.') }}
      </p>
      <pre class="raw-json">{{ JSON.stringify(network, null, 2) }}</pre>
    </AccordionContent>
  </AccordionPanel>
</template>

<style scoped>
.raw-json {
  background: #0f172a;
  color: #e2e8f0;
  padding: 16px;
  border-radius: 8px;
  font-family: var(--zp-font-mono);
  font-size: 12px;
  line-height: 1.6;
  overflow-x: auto;
  max-height: 420px;
}
</style>

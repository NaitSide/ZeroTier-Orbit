<script setup lang="ts">
import { t } from '../i18n'
import { peerStatus, type Peer } from './peerStatus'
import { computed } from 'vue'

const props = defineProps<{
  peer?: Peer | null
  isController?: boolean
}>()

const status = computed(() => {
  const cls = peerStatus(props.peer, props.isController)
  if (cls === 'controller') return { label: t('Controller'), cls }
  if (cls === 'offline') return { label: t('Offline'), cls }
  if (cls === 'relay') return { label: t('Relay'), cls }
  const ms = props.peer?.latency
  return { label: ms == null ? t('Online') : t('Online') + ' · ' + ms + ' ' + t('ms'), cls }
})
</script>

<template>
  <span class="pill" :class="status.cls">{{ status.label }}</span>
</template>

<style scoped>
.pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
}
.pill::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}
.online { background: #eafbf0; color: #16a34a; }
.relay { background: #fff7e6; color: #d97706; }
.offline { background: #fdecec; color: #dc2626; }
.controller { background: #ecfdf5; color: #047857; }
</style>

<script setup lang="ts">
import { t } from '../i18n'
import { peerStatus, type Peer } from './peerStatus'
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  peer?: Peer | null
  isController?: boolean
  stale?: boolean
  recentHandshake?: boolean
}>(), { recentHandshake: undefined })

const status = computed(() => {
  const cls = props.recentHandshake === undefined || props.stale
    ? peerStatus(props.peer, props.isController, props.stale)
    : props.recentHandshake ? 'online' : 'offline'
  if (cls === 'controller') return { label: t('Controller'), cls }
  if (cls === 'unknown') return { label: t('No data'), cls }
  if (cls === 'offline') return { label: t('Offline'), cls }
  if (cls === 'relay') return { label: t('Relay'), cls }
  const ms = props.peer?.latency
  return { label: typeof ms !== 'number' || ms < 0 ? t('Online') : t('Online') + ' · ' + ms + ' ' + t('ms'), cls }
})
</script>

<template>
  <span class="pill" :class="status.cls">{{ status.label }}</span>
</template>

<style scoped>
.pill {
  display: inline-flex;
  white-space: nowrap;
  align-items: center;
  gap: 6px;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 400;
}
.pill::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}
.online { background: var(--zp-online-bg); color: var(--zp-online-text); }
.relay { background: var(--zp-relay-bg); color: var(--zp-relay-text); }
.offline { background: var(--zp-offline-bg); color: var(--zp-offline-text); }
.unknown { background: var(--zp-bg); color: var(--zp-text-muted) }
.controller { background: var(--zp-controller-bg); color: var(--zp-controller-text); }
</style>

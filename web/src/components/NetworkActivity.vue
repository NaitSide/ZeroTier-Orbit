<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Button from 'primevue/button'
import type { MemberList } from './useMembers'
import { t } from '../i18n'
import StatusPill from './StatusPill.vue'
import { peerStatus } from './peerStatus'

const props = defineProps<{ list: MemberList; controllerAddress?: string; awgSubnet?: string }>()
defineEmits<{ members: [] }>()
const { members, loading, loaded, stale, reload } = props.list
const nodes = computed(() => members.value.filter(m => m.address !== props.controllerAddress))
const page = ref(0)
const pageSize = 6
const visible = computed(() => nodes.value.slice(page.value * pageSize, (page.value + 1) * pageSize))
watch(() => nodes.value.length, count => {
  page.value = Math.min(page.value, Math.max(0, Math.ceil(count / pageSize) - 1))
})
</script>

<template>
  <section class="zp-card">
    <div class="zp-row-between">
      <h2 class="zp-card-title" style="margin: 0">{{ t('Network activity') }}</h2>
      <Button text rounded icon="pi pi-refresh" :aria-label="t('Refresh')" :loading="loading" @click="reload" />
    </div>
    <p v-if="!loaded && loading" role="status">{{ t('Loading…') }}</p>
    <p v-else-if="loaded && !stale && !nodes.length" role="status">{{ t('No other devices in this network yet.') }}</p>
    <template v-else-if="nodes.length">
      <p class="zp-page-subtitle">{{ awgSubnet ? t('Online means a handshake in the last 3 minutes. Updates every 30 seconds.') : t('Device status as seen by the controller. Updates every 30 seconds.') }}</p>
      <div class="map">
        <div class="hub">
          <i class="pi pi-server" />
          <div>{{ awgSubnet ? 'AmneziaWG' : t('Controller') }}<small class="zp-mono">{{ awgSubnet || controllerAddress }}</small></div>
        </div>
        <div class="links" aria-hidden="true">
          <svg v-for="(node, i) in visible" :key="node.address" viewBox="0 0 100 100" preserveAspectRatio="none">
            <path :class="awgSubnet ? (!stale && node.recentHandshake ? 'online' : 'unknown') : node.authorized ? peerStatus(node.peer, false, stale) : 'pending'"
              :d="'M0 50 C46 50 54 ' + (i + 0.5) * 100 / visible.length + ' 100 ' + (i + 0.5) * 100 / visible.length" />
          </svg>
        </div>
        <div class="devices">
          <button v-for="node in visible" :key="node.address" type="button" @click="$emit('members')">
            <span>
              <strong>{{ node.name || node.address }}</strong>
              <small class="zp-mono">{{ node.ipAssignments?.[0] || (node.name ? node.address : '') }}</small>
            </span>
            <StatusPill v-if="awgSubnet || node.authorized" :recent-handshake="node.recentHandshake" :peer="node.peer" :stale="stale" />
            <small v-else>{{ t('Awaiting approval') }}</small>
          </button>
        </div>
      </div>
      <div v-if="nodes.length > pageSize" class="zp-row">
        <Button text icon="pi pi-angle-left" :aria-label="t('Previous')" :disabled="page === 0" @click="page--" />
        {{ page + 1 }} / {{ Math.ceil(nodes.length / pageSize) }}
        <Button text icon="pi pi-angle-right" :aria-label="t('Next')" :disabled="(page + 1) * pageSize >= nodes.length" @click="page++" />
      </div>
    </template>
  </section>
</template>

<style scoped>
.map {
  margin-top: 16px;
  padding: 18px;
  border-radius: 10px;
  background: radial-gradient(var(--zp-border) 0.8px, transparent 1px) center / 15px 15px var(--zp-bg);
  display: grid;
  grid-template-columns: auto 1fr minmax(46%, 340px);
  align-items: center;
}
.hub, .devices button {
  display: flex;
  align-items: center;
  gap: 10px;
  background: var(--zp-surface);
  padding: 10px 14px;
  border: 1px solid var(--zp-border);
  border-radius: 9px;
  box-shadow: var(--zp-shadow);
}
.hub { color: var(--zp-address); border-color: var(--zp-hub-border); font-weight: 600 }
small { display: block; color: var(--zp-text-muted); margin-top: 3px }
.devices { display: grid; grid-auto-rows: 1fr }
.devices button {
  margin-block: 5px;
  justify-content: space-between;
  text-align: left;
  cursor: pointer;
  font: inherit;
  color: inherit;
  overflow-wrap: anywhere;
}
.devices button:hover { border-color: var(--p-primary-500) }
.links { position: relative; align-self: stretch }
svg { position: absolute; width: 100%; height: 100% }
path { fill: none; stroke: #94a3b8; stroke-dasharray: 3 5; vector-effect: non-scaling-stroke; stroke-width: 1.5 }
.online { stroke: var(--zp-online-text) }
.relay { stroke: var(--zp-relay-text) }
.pending { stroke-dasharray: 1 5 }
@media (max-width: 760px) {
  .map { grid-template-columns: 1fr; padding: 10px }
  .links { display: none }
  .devices { border-left: 1px dashed var(--p-primary-400); margin-left: 12px; padding-left: 12px }
  .devices button { flex-wrap: wrap; padding: 8px }
}
</style>

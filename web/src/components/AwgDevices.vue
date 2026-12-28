<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowReactive, shallowRef, watch } from 'vue'
import { Download } from '@lucide/vue'
import Select from 'primevue/select'
import { freeDeviceAddresses } from './subnet'
import { useToast } from 'primevue/usetoast'
import { useConfirm } from 'primevue/useconfirm'
import ConfirmDialog from 'primevue/confirmdialog'
import Button from 'primevue/button'
import StatusPill from './StatusPill.vue'
import Dialog from 'primevue/dialog'
import InputText from 'primevue/inputtext'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import { useAuthStore } from '../stores/auth'
import { api, errorMessage } from '../api/client'
import { t, language } from '../i18n'
import type { Member, MemberList } from './useMembers'

const props = defineProps<{ networkId: string; subnet: string; list: MemberList }>()
const { members, loading, loaded, stale, failed, reload } = props.list
const auth = useAuthStore()
const confirm = useConfirm()
const toast = useToast()
const path = '/networks/' + props.networkId + '/devices'
const dialog = ref(false)
const name = ref('')
const ip = ref('')
const busy = ref(false)
const error = ref('')

// A private key is issued only once. Keep it out of persistent browser storage.
const profiles = shallowReactive(new Map<string, File>())

watch(members, devices => {
  if (!profiles.size) return
  const active = new Set(devices.map(device => device.address))
  for (const id of profiles.keys()) {
    if (!active.has(id)) profiles.delete(id)
  }
})

const available = computed(() => {
  if (!dialog.value || !loaded.value || failed.value) return []
  const taken = new Set(members.value.flatMap(device => device.ipAssignments ?? []))
  return freeDeviceAddresses(props.subnet, taken)
})
const validIP = computed(() => !!ip.value && available.value.includes(ip.value))

function warnBeforeLeaving(event: BeforeUnloadEvent) {
  event.preventDefault()
  event.returnValue = true
}

watch(() => profiles.size > 0, pending => {
  if (pending) window.addEventListener('beforeunload', warnBeforeLeaving)
  else window.removeEventListener('beforeunload', warnBeforeLeaving)
})

onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', warnBeforeLeaving)
  profiles.clear()
})

async function start() {
  name.value = ''
  error.value = ''
  ip.value = ''
  dialog.value = true
  await reload()
  if (dialog.value && !ip.value) ip.value = available.value[0] ?? ''
}

async function enroll() {
  if (busy.value || loading.value || !name.value || !validIP.value) return
  busy.value = true
  error.value = ''
  try {
    const { data, headers } = await api.post<string>(path, { name: name.value, ip: ip.value },
      { headers: { 'X-Orbit-Action': 'enroll' } })
    const deviceId = headers['x-orbit-device-id']
    const filename = /filename="([^"]+\.conf)"/.exec(headers['content-disposition'])?.[1]
    if (!deviceId || !filename || typeof data !== 'string' || !data.startsWith('[Interface]')) throw Error()
    profiles.set(deviceId, new File([data], filename, { type: 'application/octet-stream' }))
    dialog.value = false
  } catch (e) {
    error.value = t(errorMessage(e, 'Check the device list before trying again.'))
    await reload()
    if (!validIP.value) ip.value = available.value[0] ?? ''
    return
  } finally {
    busy.value = false
  }
  await reload()
}

function download(device: Member) {
  const file = profiles.get(device.address)
  if (!file || !auth.owner) return
  const link = document.createElement('a')
  link.download = file.name
  link.href = URL.createObjectURL(file)
  link.click()
  profiles.delete(device.address)
  window.setTimeout(() => URL.revokeObjectURL(link.href), 5000)
}

const revokeTarget = shallowRef<Member>()

function revoke(device: Member) {
  revokeTarget.value = device
  confirm.require({
    group: 'revoke-awg-device',
    header: t('Revoke access'),
    defaultFocus: 'reject',
    rejectProps: { label: t('Cancel'), severity: 'secondary', outlined: true },
    acceptProps: { label: t('Revoke access'), severity: 'danger', outlined: true },
    accept: async () => {
      try {
        await api.delete(path + '/' + device.address)
        profiles.delete(device.address)
        await reload()
      } catch (e) {
        toast.add({ severity: 'error', summary: t(errorMessage(e)), life: 5000 })
      }
    },
  })
}

function lastContact(device: Member) {
  if (failed.value || stale.value || device.peerUnavailable) return t('No data')
  return device.handshake ? new Date(device.handshake * 1000).toLocaleString(language.value) : t('No handshake yet')
}
</script>

<template>
  <section class="zp-card">
    <div class="zp-row toolbar">
      <strong>AmneziaWG · {{ subnet }}</strong>
      <div class="zp-row">
        <Button text icon="pi pi-refresh" :aria-label="t('Refresh')" :disabled="loading" @click="reload" />
        <Button v-if="auth.owner" icon="pi pi-plus" :label="t('Add device')" @click="start" />
      </div>
    </div>
    <p v-if="auth.owner && profiles.size" class="hint" role="status">
      {{ t('Download new profiles before leaving or reloading this page. Each file contains a private key and can only be downloaded once.') }}
    </p>
    <DataTable :value="members" data-key="address">
      <template #empty>{{ loading ? t('Loading…') : failed ? t('No data') : t('No other devices in this network yet.') }}</template>
      <Column field="name" :header="t('Name')" />
      <Column header="IPv4"><template #body="{ data }"><span class="zp-mono">{{ data.ipAssignments[0] }}</span></template></Column>
      <Column :header="t('Status')">
        <template #body="{ data }"><StatusPill :recent-handshake="data.recentHandshake" :stale="stale || data.peerUnavailable" /></template>
      </Column>
      <Column :header="t('Last handshake')"><template #body="{ data }">{{ lastContact(data) }}</template></Column>
      <Column v-if="auth.owner">
        <template #body="{ data }">
          <div class="device-actions">
            <Button v-if="profiles.has(data.address)" text :label="t('Download')" @click="download(data)">
              <template #icon><Download :size="16" aria-hidden="true" /></template>
            </Button>
            <Button outlined severity="danger" :label="t('Revoke access')" @click="revoke(data)" />
          </div>
        </template>
      </Column>
    </DataTable>
  </section>
  <ConfirmDialog v-if="auth.owner" group="revoke-awg-device" :style="{ width: 'min(400px, 94vw)' }">
    <template #message>
      <div v-if="revokeTarget" class="revoke-details">
        <p>{{ t('This profile will stop working.') }}</p>
        <dl>
          <dt>{{ t('Name') }}:</dt>
          <dd>{{ revokeTarget.name }}</dd>
          <dt>IPv4:</dt>
          <dd class="zp-mono">{{ revokeTarget.ipAssignments?.[0] ?? '—' }}</dd>
        </dl>
      </div>
    </template>
  </ConfirmDialog>
  <Dialog v-if="auth.owner" v-model:visible="dialog" modal :header="t('Add device')" :closable="!busy" :close-on-escape="!busy" :style="{ width: 'min(460px, 94vw)' }">
    <form @submit.prevent="enroll">
      <div class="zp-field">
        <label for="device-name">{{ t('Device name') }}</label>
        <InputText id="device-name" v-model.trim="name" fluid autofocus required :disabled="busy" />
      </div>
      <div class="zp-field">
        <label id="device-ip-label" for="device-ip">{{ t('Device IPv4 address') }}</label>
        <Select class="network-select" v-model="ip" input-id="device-ip" aria-labelledby="device-ip-label" fluid filter :options="available"
          :loading="loading" :disabled="busy || loading || failed || !available.length"
          :virtual-scroller-options="{ itemSize: 38 }" overlay-class="network-wizard-menu" scroll-height="206px"
          :filter-placeholder="t('Find a free address')" :empty-filter-message="t('No matching free addresses')" />
        <small v-if="failed" role="alert">{{ t('Refresh the device list and try again.') }}</small>
        <small v-else-if="!loading && !available.length" role="status">{{ t('No free addresses in this subnet.') }}</small>
        <small v-else-if="ip && !validIP">{{ t('This address is already assigned.') }}</small>
      </div>
      <p class="hint">{{ t('After creation, download the profile from the device row before leaving this page. You can only download it once.') }}</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="zp-row actions">
        <Button type="button" :label="t('Cancel')" severity="secondary" outlined :disabled="busy" @click="dialog = false" />
        <Button type="submit" :label="t('Create')" :loading="busy" :disabled="!name || !validIP || loading" />
      </div>
    </form>
  </Dialog>
</template>

<style scoped>
.revoke-details { min-width: 0; overflow-wrap: anywhere }
.revoke-details p { margin: 0 0 16px }
.revoke-details dl { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 8px 14px; align-items: baseline; margin: 0 }
.revoke-details dt { color: var(--zp-text-muted); font-size: 13px }
.revoke-details dd { margin: 0; font-weight: 500 }
.device-actions { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 4px }
.toolbar { justify-content: space-between; flex-wrap: wrap }
.actions { justify-content: flex-end; flex-wrap: wrap }
.hint { color: var(--zp-text-muted); line-height: 1.5; font-size: 13px }
[role=alert] { color: var(--p-red-500) }
</style>

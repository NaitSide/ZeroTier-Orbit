<script setup lang="ts">
import { ref } from 'vue'
import { useToast } from 'primevue/usetoast'
import { useConfirm } from 'primevue/useconfirm'
import Button from 'primevue/button'
import Checkbox from 'primevue/checkbox'
import Dialog from 'primevue/dialog'
import InputText from 'primevue/inputtext'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import { useAuthStore } from '../stores/auth'
import { api, errorMessage } from '../api/client'
import { t, language } from '../i18n'
import type { Member, MemberList } from './useMembers'

const props = defineProps<{ networkId: string; subnet: string; list: MemberList }>()
defineEmits<{ deleteNetwork: [] }>()
const { members, loading, stale, failed, reload } = props.list
const auth = useAuthStore()
const confirm = useConfirm()
const toast = useToast()
const path = '/networks/' + props.networkId + '/devices'
const dialog = ref(false)
const name = ref('')
const ip = ref('')
const monitor = ref(false)
const busy = ref(false)
const error = ref('')

function start() {
  name.value = ''
  ip.value = ''
  monitor.value = false
  error.value = ''
  dialog.value = true
}

async function enroll() {
  if (busy.value || !name.value || !ip.value) return
  busy.value = true
  error.value = ''
  try {
    const { data, headers } = await api.post<string>(path, { name: name.value, ip: ip.value, monitor: monitor.value },
      { headers: { 'X-Orbit-Action': 'enroll' } })
    if (typeof data !== 'string' || !data.startsWith('[Interface]')) throw Error()
    const link = document.createElement('a')
    link.href = URL.createObjectURL(new Blob([data], { type: 'application/octet-stream' }))
    link.download = /orbit-[0-9a-f]{8}\.conf/.exec(headers['content-disposition'])?.[0] ?? 'orbit.conf'
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(link.href), 5000)
    dialog.value = false
    toast.add({ severity: 'success', summary: t('Import the file into AmneziaWG. It contains a private key and can only be downloaded once.'), life: 7000 })
  } catch (e) {
    error.value = t(errorMessage(e, 'If the download failed, revoke the device and create a new profile.'))
  } finally {
    busy.value = false
    void reload()
  }
}

function revoke(device: Member) {
  confirm.require({
    header: t('Revoke access'),
    message: device.name + ' (' + device.ipAssignments?.[0] + '). ' + t('This profile will stop working.'),
    rejectProps: { label: t('Cancel'), severity: 'secondary', outlined: true },
    acceptProps: { label: t('Revoke access'), severity: 'danger' },
    accept: async () => {
      try {
        await api.delete(path + '/' + device.address)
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
    <p class="hint">{{ t('Only monitoring stations can exchange traffic with all devices in this network. Workstations cannot reach one another.') }}</p>
    <p v-if="failed || stale" role="alert">{{ t('Device status unavailable') }}</p>
    <DataTable :value="members" data-key="address">
      <template #empty>{{ loading ? t('Loading…') : failed ? t('No data') : t('No other devices in this network yet.') }}</template>
      <Column field="name" :header="t('Name')" />
      <Column header="IPv4"><template #body="{ data }"><span class="zp-mono">{{ data.ipAssignments[0] }}</span></template></Column>
      <Column :header="t('Role')"><template #body="{ data }">{{ data.monitor ? t('Monitoring station') : t('Workstation') }}</template></Column>
      <Column :header="t('Last handshake')"><template #body="{ data }">{{ lastContact(data) }}</template></Column>
      <Column v-if="auth.owner">
        <template #body="{ data }">
          <Button text severity="danger" :label="t('Revoke access')" @click="revoke(data)" />
        </template>
      </Column>
    </DataTable>
  </section>
  <Button v-if="auth.owner" class="remove" outlined severity="danger" :label="t('Delete network')" @click="$emit('deleteNetwork')" />
  <Dialog v-if="auth.owner" v-model:visible="dialog" modal :header="t('Add device')" :closable="!busy" :close-on-escape="!busy" :style="{ width: 'min(460px, 94vw)' }">
    <form @submit.prevent="enroll">
      <div class="zp-field">
        <label for="device-name">{{ t('Device name') }}</label>
        <InputText id="device-name" v-model.trim="name" fluid autofocus required :disabled="busy" />
      </div>
      <div class="zp-field">
        <label for="device-ip">{{ t('Device IPv4 address') }} · {{ subnet }}</label>
        <InputText id="device-ip" v-model.trim="ip" fluid required :disabled="busy" />
      </div>
      <div class="zp-row">
        <Checkbox input-id="device-monitor" v-model="monitor" binary :disabled="busy" />
        <label for="device-monitor">{{ t('Monitoring station') }}</label>
      </div>
      <p class="hint">{{ t('Only monitoring stations can exchange traffic with all devices in this network. Workstations cannot reach one another.') }}</p>
      <p class="hint">{{ t('Import the file into AmneziaWG. It contains a private key and can only be downloaded once.') }}</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="zp-row actions">
        <Button type="button" :label="t('Cancel')" severity="secondary" outlined :disabled="busy" @click="dialog = false" />
        <Button type="submit" :label="t('Create and download profile')" :loading="busy" :disabled="!name || !ip" />
      </div>
    </form>
  </Dialog>
</template>

<style scoped>
.toolbar { justify-content: space-between; flex-wrap: wrap }
.actions { justify-content: flex-end; flex-wrap: wrap }
.hint { color: var(--zp-text-muted); line-height: 1.5; font-size: 13px }
.remove { margin-top: 20px }
[role=alert] { color: var(--p-red-500) }
</style>

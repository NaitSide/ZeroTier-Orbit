<script setup lang="ts">
import { t } from '../i18n'
import { computed, onMounted, ref } from 'vue'
import { useOrgsStore } from '../stores/orgs'
import { useRouter } from 'vue-router'
import { useToast } from 'primevue/usetoast'
import { api, errorMessage } from '../api/client'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import { directSubnets, type NetworkRoute } from '../components/subnet'
import { useConfirm } from 'primevue/useconfirm'
import ConfirmDialog from 'primevue/confirmdialog'
import Menu from 'primevue/menu'
import GroupNetworkDialog from '../components/GroupNetworkDialog.vue'
import NetworkWizard from '../components/NetworkWizard.vue'
import Tag from 'primevue/tag'
import { useAuthStore } from '../stores/auth'
import Skeleton from 'primevue/skeleton'

interface NetworkSummary {
  engine?: string
  id: string
  nwid: string
  name: string
  private: boolean
  memberCount: number
  organization?: string
  groupId?: string
  routes?: NetworkRoute[]
}

const confirm = useConfirm()
const router = useRouter()
const toast = useToast()

const networks = ref<(NetworkSummary & { subnets: string[] })[]>([])
const incomplete = ref(false)
const loading = ref(true)

const createDialogOpen = ref(false)
const auth = useAuthStore()
const orgs = useOrgsStore()
const firstRun = ref(false)

async function loadNetworks() {
  loading.value = true
  incomplete.value = false
  try {
    const [personalResponse] = await Promise.all([
      auth.owner ? api.get<NetworkSummary[]>('/networks') : { data: [] as NetworkSummary[] },
      orgs.load(true),
    ])
    const personal = personalResponse.data
    if ('headers' in personalResponse && personalResponse.headers['x-orbit-incomplete']) incomplete.value = true
    // Fetch through the membership-checked endpoints. A network can move while requests run.
    const byId = new Map(personal.map(network => [network.nwid, network]))
    const results = await Promise.allSettled(orgs.organizations.map(async org => {
      const { data, headers } = await api.get<NetworkSummary[]>(`/organizations/${encodeURIComponent(org.id)}/networks`)
      if (headers['x-orbit-incomplete']) incomplete.value = true
      return data.map(network => ({ ...network, organization: org.name, groupId: org.id }))
    }))
    for (const result of results) {
      if (result.status === 'rejected') {
        incomplete.value = true
        continue
      }
      for (const network of result.value) byId.set(network.nwid, network)
    }
    networks.value = [...byId.values()]
      .sort((a, b) => (a.name || '').localeCompare(b.name || '') || a.nwid.localeCompare(b.nwid))
      .map(network => ({ ...network, subnets: directSubnets(network.routes) }))
  } catch (err) {
    networks.value = []
    incomplete.value = true
    toast.add({ severity: 'error', summary: t('Could not load networks'), detail: errorMessage(err), life: 5000 })
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  await loadNetworks()
  if (!auth.owner || incomplete.value || networks.value.length || auth.mustChangePassword) return
  const key = 'orbit.wizard.' + auth.username
  try {
    if (localStorage.getItem(key)) return
    localStorage.setItem(key, 'seen')
  } catch { /* A blocked browser store should not prevent setup. */ }
  firstRun.value = true
  createDialogOpen.value = true
})

function dismissWizard() {
  createDialogOpen.value = false
  firstRun.value = false
}

const showGroup = computed(() => networks.value.some(network => network.groupId))
const actions = ref<InstanceType<typeof Menu>>()
const selected = ref<NetworkSummary>()
const operation = ref<'create' | 'assign'>()

function showActions(event: Event, network: NetworkSummary) {
  selected.value = network
  actions.value?.toggle(event)
}

const networkActions = computed(() => {
  const network = selected.value
  if (!network) return []
  if (!network.groupId) {
    const create = { label: t('Create group'), icon: 'pi pi-folder-plus', command: () => { operation.value = 'create' } }
    return orgs.organizations.length ? [
      { label: t('Add to group'), icon: 'pi pi-folder', command: () => { operation.value = 'assign' } },
      create,
    ] : [create]
  }
  return [
    { label: t('Move to another group'), icon: 'pi pi-arrow-right', command: () => { operation.value = 'assign' } },
    { label: t('Remove from group'), icon: 'pi pi-minus-circle', command: () => confirm.require({
      group: 'my-networks', header: t('Remove from group'),
      message: [network.name, network.engine === 'amneziawg' ? network.routes?.[0]?.target : network.nwid, network.organization, t('Group members will lose access to this network in Orbit.')].filter(Boolean).join(' · '),
      acceptProps: { label: t('Detach'), severity: 'danger', outlined: true },
      rejectProps: { label: t('Cancel'), severity: 'secondary', outlined: true },
      accept: async () => {
        try {
          await api.delete('/organizations/' + network.groupId + '/networks/' + network.nwid)
          await loadNetworks()
        } catch (err) {
          toast.add({ severity: 'error', summary: t('Could not save changes'), detail: t(errorMessage(err)), life: 5000 })
        }
      },
    }) },
  ]
})

function openNetwork(network: { nwid: string }) {
  router.push({ name: 'network-detail', params: { id: network.nwid } })
}
</script>

<template>
  <div class="zp-page">
    <div class="zp-page-header">
      <h1>{{ t('My networks') }}</h1>
      <span v-if="!auth.owner" class="zp-page-subtitle">{{ t('View only') }}</span>
      <div v-else class="zp-actions">
        <Button :label="t('Create network')" icon="pi pi-plus" @click="createDialogOpen = true" />
      </div>
    </div>

    <div v-if="incomplete" class="zp-row" role="alert">
      {{ t('Some networks could not be loaded.') }}
      <Button :label="t('Retry')" text @click="loadNetworks" />
    </div>
    <div class="zp-card" style="padding: 0">
      <div v-if="loading" style="padding: 22px">
        <Skeleton height="2.4rem" class="mb-2" v-for="i in 3" :key="i" style="margin-bottom: 10px" />
      </div>

      <div v-else-if="networks.length === 0 && !incomplete" class="zp-empty">
        <i class="pi pi-sitemap" style="font-size: 28px; opacity: 0.4" />
        <p>{{ auth.owner ? t('No networks yet. Create one to get started.') : t('No networks have been shared with you yet.') }}</p>
        <Button v-if="auth.owner" :label="t('Create network')" icon="pi pi-plus" @click="createDialogOpen = true" />
      </div>

      <DataTable v-else-if="networks.length" :value="networks" data-key="nwid" @row-click="(e) => openNetwork(e.data)" row-hover style="cursor: pointer">
        <Column field="name" :header="t('Name')">
          <template #body="{ data }">
            <span style="font-weight: 550">{{ data.name || t('(unnamed)') }}</span>
          </template>
        </Column>
        <Column v-if="showGroup" field="organization" :header="t('Group')">
          <template #body="{ data }">{{ data.organization ?? '—' }}</template>
        </Column>
        <Column v-if="auth.engines === 'both'" :header="t('Engine')">
          <template #body="{ data }">{{ data.engine === 'amneziawg' ? 'AmneziaWG' : 'ZeroTier' }}</template>
        </Column>
        <Column v-if="networks.some(n => n.engine !== 'amneziawg')" field="nwid" :header="t('Network ID')">
          <template #body="{ data }">
            <span v-if="data.engine !== 'amneziawg'" class="zp-mono network-id">{{ data.nwid }}</span>
            <span v-else>—</span>
          </template>
        </Column>
        <Column field="subnets" :header="t('Subnet')">
          <template #body="{ data }">
            <span v-if="!data.subnets.length">—</span>
            <div v-for="cidr in data.subnets" :key="cidr" class="zp-mono subnet">{{ cidr }}</div>
          </template>
        </Column>
        <Column field="private" :header="t('Access')">
          <template #body="{ data }">
            <Tag :severity="data.private ? 'info' : 'warn'" :value="data.private ? t('Private') : t('Public')" />
          </template>
        </Column>
        <Column field="memberCount" :header="t('Members')" />
        <Column v-if="auth.owner" header="" style="width: 48px">
          <template #body="{ data }">
            <Button icon="pi pi-ellipsis-v" text rounded aria-haspopup="menu" :disabled="incomplete"
              :aria-label="t('Network actions') + ' · ' + (data.name || data.nwid)" @click.stop="showActions($event, data)" />
          </template>
        </Column>
      </DataTable>
    </div>

    <template v-if="auth.owner">
      <ConfirmDialog group="my-networks" />
      <Menu ref="actions" :model="networkActions" popup />
      <GroupNetworkDialog v-if="operation && selected" :network="selected" :create="operation === 'create'"
        @close="operation = undefined" @changed="operation = undefined; loadNetworks()" />
    </template>
    <NetworkWizard v-if="auth.owner && createDialogOpen" :first-run="firstRun" @close="dismissWizard" @created="openNetwork" />
  </div>
</template>

<style scoped>
.network-id, .subnet { white-space: nowrap; word-break: normal }
.subnet + .subnet { margin-top: 4px }
</style>

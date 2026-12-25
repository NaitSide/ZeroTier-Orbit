<script setup lang="ts">
import { t } from '../i18n'
import { computed, onMounted, ref } from 'vue'
import type { Organization } from '../stores/orgs'
import { useRouter } from 'vue-router'
import { useToast } from 'primevue/usetoast'
import { useConfirm } from 'primevue/useconfirm'
import { api, errorMessage } from '../api/client'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import Tag from 'primevue/tag'
import Dialog from 'primevue/dialog'
import InputText from 'primevue/inputtext'
import Skeleton from 'primevue/skeleton'
import Checkbox from 'primevue/checkbox'

interface NetworkSummary {
  id: string
  nwid: string
  name: string
  private: boolean
  memberCount: number
  organization?: string
}

const router = useRouter()
const toast = useToast()
const confirm = useConfirm()

const networks = ref<NetworkSummary[]>([])
const unassignedOnly = ref(false)
const visibleNetworks = computed(() => unassignedOnly.value
  ? networks.value.filter(network => network.organization === undefined)
  : networks.value)
const incomplete = ref(false)
const loading = ref(true)

const createDialogOpen = ref(false)
const newNetworkName = ref('')
const creating = ref(false)

async function loadNetworks() {
  loading.value = true
  incomplete.value = false
  try {
    const [{ data: personal }, { data: organizations }] = await Promise.all([
      api.get<NetworkSummary[]>('/networks'),
      api.get<Organization[]>('/organizations'),
    ])
    // Fetch through the membership-checked endpoints. A network can move while requests run.
    const byId = new Map(personal.map(network => [network.nwid, network]))
    const results = await Promise.allSettled(organizations.map(async org => {
      const { data } = await api.get<NetworkSummary[]>(`/organizations/${encodeURIComponent(org.id)}/networks`)
      return data.map(network => ({ ...network, organization: org.name }))
    }))
    for (const result of results) {
      if (result.status === 'rejected') {
        incomplete.value = true
        continue
      }
      for (const network of result.value) byId.set(network.nwid, network)
    }
    networks.value = [...byId.values()].sort((a, b) =>
      (a.name || '').localeCompare(b.name || '') || a.nwid.localeCompare(b.nwid))
  } catch (err) {
    networks.value = []
    incomplete.value = true
    toast.add({ severity: 'error', summary: t('Could not load networks'), detail: errorMessage(err), life: 5000 })
  } finally {
    loading.value = false
  }
}

onMounted(loadNetworks)

async function createNetwork() {
  creating.value = true
  try {
    await api.post('/networks', { name: newNetworkName.value || t('New network') })
    unassignedOnly.value = false
    createDialogOpen.value = false
    newNetworkName.value = ''
    await loadNetworks()
    toast.add({ severity: 'success', summary: t('Network created'), life: 3000 })
  } catch (err) {
    toast.add({ severity: 'error', summary: t('Could not create network'), detail: errorMessage(err), life: 5000 })
  } finally {
    creating.value = false
  }
}

function confirmDelete(network: NetworkSummary) {
  confirm.require({
    message: `${t('Delete network permanently?')} ${network.nwid}`,
    header: t('Delete network'),
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', label: t('Delete') },
    rejectProps: { severity: 'secondary', outlined: true, label: t('Cancel') },
    accept: async () => {
      try {
        await api.delete(`/networks/${network.nwid}`)
        await loadNetworks()
        toast.add({ severity: 'success', summary: t('Network deleted'), life: 3000 })
      } catch (err) {
        toast.add({ severity: 'error', summary: t('Could not delete network'), detail: errorMessage(err), life: 5000 })
      }
    },
  })
}

function openNetwork(network: NetworkSummary) {
  router.push({ name: 'network-detail', params: { id: network.nwid } })
}
</script>

<template>
  <div class="zp-page">
    <div class="zp-page-header">
      <h1>{{ t('My networks') }}</h1>
      <div class="zp-actions">
        <label class="zp-row" style="cursor: pointer">
          <Checkbox v-model="unassignedOnly" binary />
          {{ t('Without organization') }}
        </label>
        <Button :label="t('Add network')" icon="pi pi-plus" @click="createDialogOpen = true" />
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

      <div v-else-if="visibleNetworks.length === 0 && !incomplete" class="zp-empty">
        <i class="pi pi-sitemap" style="font-size: 28px; opacity: 0.4" />
        <p>{{ unassignedOnly ? t('No networks without an organization.') : t('No networks yet. Create one to get started.') }}</p>
        <Button :label="t('Add network')" icon="pi pi-plus" @click="createDialogOpen = true" />
      </div>

      <DataTable v-else-if="visibleNetworks.length" :value="visibleNetworks" data-key="nwid" @row-click="(e) => openNetwork(e.data)" row-hover style="cursor: pointer">
        <Column field="name" :header="t('Name')">
          <template #body="{ data }">
            <span style="font-weight: 550">{{ data.name || t('(unnamed)') }}</span>
          </template>
        </Column>
        <Column field="organization" :header="t('Organization')">
          <template #body="{ data }">{{ data.organization ?? t('Without organization') }}</template>
        </Column>
        <Column field="nwid" :header="t('Network ID')">
          <template #body="{ data }">
            <span class="zp-mono">{{ data.nwid }}</span>
          </template>
        </Column>
        <Column field="private" :header="t('Access')">
          <template #body="{ data }">
            <Tag :severity="data.private ? 'info' : 'warn'" :value="data.private ? t('Private') : t('Public')" />
          </template>
        </Column>
        <Column field="memberCount" :header="t('Members')" />
        <Column header="" style="width: 50px">
          <template #body="{ data }">
            <Button
              v-if="data.organization === undefined"
              icon="pi pi-trash"
              severity="danger"
              text
              rounded
              :aria-label="t('Delete network')"
              @click.stop="confirmDelete(data)"
            />
          </template>
        </Column>
      </DataTable>
    </div>

    <Dialog v-model:visible="createDialogOpen" :header="t('Add network')" modal style="width: min(420px, 92vw)">
      <div class="zp-field">
        <label for="newNetworkName">{{ t('Network name') }}</label>
        <InputText id="newNetworkName" v-model="newNetworkName" fluid autofocus :placeholder="t('e.g. cartorios-vpn')" />
      </div>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 18px">
        <Button :label="t('Cancel')" severity="secondary" outlined @click="createDialogOpen = false" />
        <Button :label="t('Create')" :loading="creating" @click="createNetwork" />
      </div>
    </Dialog>
  </div>
</template>

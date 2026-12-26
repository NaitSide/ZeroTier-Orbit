<script setup lang="ts">
import { t } from '../i18n'
import { onMounted, ref } from 'vue'
import type { Organization } from '../stores/orgs'
import { useRouter } from 'vue-router'
import { useToast } from 'primevue/usetoast'
import { api, errorMessage } from '../api/client'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import NetworkWizard from '../components/NetworkWizard.vue'
import Tag from 'primevue/tag'
import { useAuthStore } from '../stores/auth'
import Skeleton from 'primevue/skeleton'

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

const networks = ref<NetworkSummary[]>([])
const incomplete = ref(false)
const loading = ref(true)

const createDialogOpen = ref(false)
const auth = useAuthStore()
const firstRun = ref(false)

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

onMounted(async () => {
  await loadNetworks()
  if (incomplete.value || networks.value.length || auth.mustChangePassword) return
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

function openNetwork(network: { nwid: string }) {
  router.push({ name: 'network-detail', params: { id: network.nwid } })
}
</script>

<template>
  <div class="zp-page">
    <div class="zp-page-header">
      <h1>{{ t('My networks') }}</h1>
      <div class="zp-actions">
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

      <div v-else-if="networks.length === 0 && !incomplete" class="zp-empty">
        <i class="pi pi-sitemap" style="font-size: 28px; opacity: 0.4" />
        <p>{{ t('No networks yet. Create one to get started.') }}</p>
        <Button :label="t('Add network')" icon="pi pi-plus" @click="createDialogOpen = true" />
      </div>

      <DataTable v-else-if="networks.length" :value="networks" data-key="nwid" @row-click="(e) => openNetwork(e.data)" row-hover style="cursor: pointer">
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
      </DataTable>
    </div>

    <NetworkWizard v-if="createDialogOpen" :first-run="firstRun" @close="dismissWizard" @created="openNetwork" />
  </div>
</template>

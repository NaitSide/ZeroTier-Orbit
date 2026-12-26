<script setup lang="ts">
import { organizationCounts, t } from '../i18n'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useToast } from 'primevue/usetoast'
import { useConfirm } from 'primevue/useconfirm'
import ConfirmDialog from 'primevue/confirmdialog'
import { api, errorMessage } from '../api/client'
import { useAuthStore } from '../stores/auth'
import Tabs from 'primevue/tabs'
import TabList from 'primevue/tablist'
import Tab from 'primevue/tab'
import TabPanels from 'primevue/tabpanels'
import TabPanel from 'primevue/tabpanel'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import Tag from 'primevue/tag'
import Dialog from 'primevue/dialog'
import InputText from 'primevue/inputtext'
import Select from 'primevue/select'
import Skeleton from 'primevue/skeleton'

interface OrgMember {
  username: string
  role: 'ADMIN' | 'USER'
}

interface Organization {
  id: string
  name: string
  members: OrgMember[]
  networkIds: string[]
}

interface NetworkSummary {
  nwid: string
  name: string
  private: boolean
  memberCount: number
}

const props = defineProps<{ id: string }>()
// The router keys this view by organization. Finish pending writes for their original ID.
const orgId = props.id
const requests = new AbortController()
onBeforeUnmount(() => requests.abort())
const router = useRouter()
const toast = useToast()
const confirm = useConfirm()
const auth = useAuthStore()

const org = ref<Organization | null>(null)
const networks = ref<NetworkSummary[]>([])
const loading = ref(true)
const loadError = ref('')

const myRole = computed(() => org.value?.members.find((m) => m.username === auth.username)?.role)
const isAdmin = computed(() => myRole.value === 'ADMIN')

async function load() {
  const { signal } = requests
  if (signal.aborted) return
  loading.value = true
  loadError.value = ''
  try {
    const [{ data: orgData }, { data: netData }] = await Promise.all([
      api.get<Organization>(`/organizations/${orgId}`, { signal }),
      api.get<NetworkSummary[]>(`/organizations/${orgId}/networks`, { signal }),
    ])
    org.value = orgData
    networks.value = netData
  } catch (err) {
    if (!signal.aborted) loadError.value = errorMessage(err, t('Could not load organization'))
  } finally {
    loading.value = false
  }
}
onMounted(load)

// ---- Create + assign network ----
const createNetOpen = ref(false)
const newNetName = ref('')
const creatingNet = ref(false)

async function createNetwork() {
  creatingNet.value = true
  try {
    const { data: net } = await api.post('/networks', { name: newNetName.value || t('New network') })
    await api.post(`/organizations/${orgId}/networks/${net.nwid}`)
    if (requests.signal.aborted) return
    createNetOpen.value = false
    newNetName.value = ''
    openNetwork(net)
    toast.add({ severity: 'success', summary: t('Network created'), life: 3000 })
  } catch (err) {
    if (!requests.signal.aborted) toast.add({ severity: 'error', summary: t('Could not create network'), detail: errorMessage(err), life: 5000 })
  } finally {
    creatingNet.value = false
  }
}

function openNetwork(network: NetworkSummary) {
  router.push({ name: 'network-detail', params: { id: network.nwid } })
}

function removeFromOrg(network: NetworkSummary) {
  confirm.require({
    group: 'organization',
    message: `Remove "${network.name}" from this organization? The network itself is not deleted.`,
    header: t('Remove network'),
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', label: t('Remove') },
    rejectProps: { severity: 'secondary', outlined: true, label: t('Cancel') },
    accept: async () => {
      await api.delete(`/organizations/${orgId}/networks/${network.nwid}`)
      await load()
    },
  })
}

// ---- Members ----
const addMemberOpen = ref(false)
const newMemberName = ref('')
const newMemberRole = ref<'ADMIN' | 'USER'>('USER')
const addingMember = ref(false)
const roleOptions = [
  { label: t('Admin'), value: 'ADMIN' },
  { label: t('User'), value: 'USER' },
]

async function addMember() {
  if (!newMemberName.value) return
  addingMember.value = true
  try {
    await api.post(`/organizations/${orgId}/members`, { username: newMemberName.value, role: newMemberRole.value })
    if (requests.signal.aborted) return
    addMemberOpen.value = false
    newMemberName.value = ''
    await load()
    toast.add({ severity: 'success', summary: t('Member added'), life: 3000 })
  } catch (err) {
    if (!requests.signal.aborted) toast.add({ severity: 'error', summary: t('Could not add member'), detail: errorMessage(err), life: 5000 })
  } finally {
    addingMember.value = false
  }
}

function removeMember(member: OrgMember) {
  confirm.require({
    group: 'organization',
    message: `Remove ${member.username} from this organization?`,
    header: t('Remove member'),
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', label: t('Remove') },
    rejectProps: { severity: 'secondary', outlined: true, label: t('Cancel') },
    accept: async () => {
      await api.delete(`/organizations/${orgId}/members/${member.username}`)
      await load()
    },
  })
}
</script>

<template>
  <div class="zp-page">
    <ConfirmDialog group="organization" />
    <div v-if="loading">
      <Skeleton height="2.4rem" style="margin-bottom: 14px" />
      <Skeleton height="10rem" />
    </div>

    <div v-else-if="loadError" class="zp-empty" role="alert">
      <p>{{ loadError }}</p>
      <Button :label="t('Retry')" icon="pi pi-refresh" @click="load" />
    </div>

    <template v-else-if="org">
      <div class="zp-page-header">
        <div>
          <h1>{{ org.name }}</h1>
          <p class="zp-page-subtitle">{{ organizationCounts(org.members.length, networks.length) }}</p>
        </div>
      </div>

      <Tabs class="zp-section-tabs" value="networks">
        <TabList>
          <Tab value="networks">{{ t('Networks') }}</Tab>
          <Tab value="members">{{ t('Members') }}</Tab>
        </TabList>
        <TabPanels>
          <TabPanel value="networks">
            <div class="zp-row-between" style="margin-bottom: 12px">
              <span />
              <Button v-if="isAdmin" :label="t('Add network')" icon="pi pi-plus" size="small" @click="createNetOpen = true" />
            </div>
            <div class="zp-card" style="padding: 0">
              <div v-if="networks.length === 0" class="zp-empty">
                <i class="pi pi-sitemap" style="font-size: 26px; opacity: 0.4" />
                <p>{{ t('No networks in this organization yet.') }}</p>
              </div>
              <DataTable v-else :value="networks" @row-click="(e) => openNetwork(e.data)" row-hover style="cursor: pointer">
                <Column field="name" :header="t('Name')" />
                <Column field="nwid" :header="t('Network ID')">
                  <template #body="{ data }"><span class="zp-mono">{{ data.nwid }}</span></template>
                </Column>
                <Column field="private" :header="t('Access')">
                  <template #body="{ data }">
                    <Tag :severity="data.private ? 'info' : 'warn'" :value="data.private ? t('Private') : t('Public')" />
                  </template>
                </Column>
                <Column field="memberCount" :header="t('Members')" />
                <Column v-if="isAdmin" header="" style="width: 50px">
                  <template #body="{ data }">
                    <Button icon="pi pi-times" text rounded :aria-label="t('Remove from organization')" @click.stop="removeFromOrg(data)" />
                  </template>
                </Column>
              </DataTable>
            </div>
          </TabPanel>

          <TabPanel value="members">
            <div class="zp-row-between" style="margin-bottom: 12px">
              <span />
              <Button v-if="isAdmin" :label="t('Add member')" icon="pi pi-plus" size="small" @click="addMemberOpen = true" />
            </div>
            <div class="zp-card" style="padding: 0">
              <DataTable :value="org.members">
                <Column field="username" :header="t('Username')" />
                <Column field="role" :header="t('Role')">
                  <template #body="{ data }">
                    <Tag :severity="data.role === 'ADMIN' ? 'info' : 'secondary'" :value="data.role" />
                  </template>
                </Column>
                <Column v-if="isAdmin" header="" style="width: 50px">
                  <template #body="{ data }">
                    <Button icon="pi pi-trash" severity="danger" text rounded :aria-label="t('Remove member')" @click="removeMember(data)" />
                  </template>
                </Column>
              </DataTable>
            </div>
          </TabPanel>
        </TabPanels>
      </Tabs>
    </template>

    <Dialog v-model:visible="createNetOpen" :header="t('Add network')" modal style="width: min(420px, 92vw)">
      <div class="zp-field">
        <label for="newNetName">{{ t('Network name') }}</label>
        <InputText id="newNetName" v-model="newNetName" fluid autofocus :placeholder="t('e.g. sample_net')" />
      </div>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 10px">
        <Button :label="t('Cancel')" severity="secondary" outlined @click="createNetOpen = false" />
        <Button :label="t('Create')" :loading="creatingNet" @click="createNetwork" />
      </div>
    </Dialog>

    <Dialog v-model:visible="addMemberOpen" :header="t('Add member')" modal style="width: 420px">
      <div class="zp-field">
        <label for="newMemberName">{{ t('Username') }}</label>
        <InputText id="newMemberName" v-model="newMemberName" fluid autofocus placeholder="must already have an Orbit account" />
      </div>
      <div class="zp-field">
        <label for="newMemberRole">{{ t('Role') }}</label>
        <Select id="newMemberRole" v-model="newMemberRole" :options="roleOptions" option-label="label" option-value="value" fluid />
      </div>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 10px">
        <Button :label="t('Cancel')" severity="secondary" outlined @click="addMemberOpen = false" />
        <Button :label="t('Add')" :loading="addingMember" @click="addMember" />
      </div>
    </Dialog>
  </div>
</template>

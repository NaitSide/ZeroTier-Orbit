<script setup lang="ts">
import { organizationCounts, t } from '../i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useToast } from 'primevue/usetoast'
import { useConfirm } from 'primevue/useconfirm'
import ConfirmDialog from 'primevue/confirmdialog'
import { api, errorMessage } from '../api/client'
import { useAuthStore } from '../stores/auth'
import { useOrgsStore, type OrgMember, type Organization } from '../stores/orgs'
import { isAxiosError } from 'axios'
import Tabs from 'primevue/tabs'
import TabList from 'primevue/tablist'
import Tab from 'primevue/tab'
import TabPanels from 'primevue/tabpanels'
import TabPanel from 'primevue/tabpanel'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import GroupNetworkDialog from '../components/GroupNetworkDialog.vue'
import NetworkWizard from '../components/NetworkWizard.vue'
import Tag from 'primevue/tag'
import Dialog from 'primevue/dialog'
import Menu from 'primevue/menu'
import Select from 'primevue/select'
import InputText from 'primevue/inputtext'
import Skeleton from 'primevue/skeleton'

interface NetworkSummary {
  routes?: { target: string }[]
  engine?: string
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
const orgs = useOrgsStore()

const org = ref<Organization | null>(null)
const networks = ref<NetworkSummary[]>([])
const loading = ref(true)
const incomplete = ref(false)
const loadError = ref('')

async function load() {
  const { signal } = requests
  if (signal.aborted) return
  loading.value = true
  loadError.value = ''
  try {
    const [{ data: orgData }, { data: netData, headers }] = await Promise.all([
      api.get<Organization>(`/organizations/${orgId}`, { signal }),
      api.get<NetworkSummary[]>(`/organizations/${orgId}/networks`, { signal }),
    ])
    editingName.value = false
    org.value = orgData
    incomplete.value = !!headers['x-orbit-incomplete']
    networks.value = netData
  } catch (err) {
    if (signal.aborted) return
    if (isAxiosError(err) && [403, 404].includes(err.response?.status ?? 0)) {
      org.value = null
      networks.value = []
      orgs.clear()
      void orgs.load().catch(() => { /* Keep inaccessible organizations out of the menu. */ })
    }
    loadError.value = t(errorMessage(err, 'Could not load group'))
  } finally {
    loading.value = false
  }
}
onMounted(load)

// ---- Create + assign network ----
const createNetOpen = ref(false)

function openNetwork(network: { nwid: string }) {
  router.push({ name: 'network-detail', params: { id: network.nwid } })
}

const actions = ref<InstanceType<typeof Menu>>()
const selected = ref<NetworkSummary>()
const moving = ref<NetworkSummary>()
const addingExisting = ref(false)
const addMenu = ref<InstanceType<typeof Menu>>()
const addActions = computed(() => [
  { label: t('Create network'), icon: 'pi pi-plus', command: () => { createNetOpen.value = true } },
  { label: t('Select existing network'), icon: 'pi pi-list', command: () => { addingExisting.value = true } },
])

function groupChanged() {
  moving.value = undefined
  addingExisting.value = false
  void load()
}
const editingName = ref(false)
const renameForm = ref<HTMLFormElement>()
const draftName = ref('')

async function editName() {
  draftName.value = org.value?.name ?? ''
  editingName.value = true
  await nextTick()
  renameForm.value?.querySelector('input')?.select()
}

const saving = ref(false)

function showActions(event: Event, network: NetworkSummary) {
  selected.value = network
  actions.value?.toggle(event)
}

async function change(write: () => Promise<unknown>, removed = false) {
  if (saving.value) return
  saving.value = true
  try {
    await write()
    if (removed) {
      orgs.organizations = orgs.organizations.filter(item => item.id !== orgId)
      if (!requests.signal.aborted) await router.replace({ name: 'networks' })
    } else if (!requests.signal.aborted) {
      await load()
    }
  } catch (err) {
    if (requests.signal.aborted) return
    toast.add({ severity: 'error', summary: t('Could not save changes'), detail: t(errorMessage(err)), life: 5000 })
  } finally {
    saving.value = false
  }
}

async function rename() {
  const name = draftName.value.trim()
  if (!editingName.value || !org.value || saving.value || !name || name === org.value.name) return
  await change(async () => {
    await api.patch(`/organizations/${orgId}`, { name })
    const entry = orgs.organizations.find(item => item.id === orgId)
    if (entry) entry.name = name
    editingName.value = false
  })
}

function confirmRemoval(path: string, header: string, message: string, detach = false) {
  confirm.require({
    group: 'organization',
    header, message,
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', outlined: true, label: t(detach ? 'Detach' : 'Delete') },
    rejectProps: { severity: 'secondary', outlined: true, label: t('Cancel') },
    accept: () => change(() => api.delete(path), path === `/organizations/${orgId}`),
  })
}

function networkActions(network: NetworkSummary) {
  const label = network.engine === 'amneziawg'
    ? [network.name, network.routes?.[0]?.target].filter(Boolean).join(' · ')
    : (network.name || t('Network')) + ' · ' + network.nwid
  return [
    { label: t('Move to another group'), icon: 'pi pi-arrow-right', command: () => {
      moving.value = network
    } },
    { label: t('Remove from group'), icon: 'pi pi-minus-circle', command: () =>
      confirmRemoval(`/organizations/${orgId}/networks/${network.nwid}`, t('Remove from group'),
        label + '. ' + t('The network will stay in My networks.'), true) },
    { separator: true },
    { label: t('Delete network'), icon: 'pi pi-trash', command: () =>
      confirmRemoval(`/networks/${network.nwid}`, t('Delete network'), label + '. ' + t('Delete network permanently?')) },
  ]
}

function deleteOrganization() {
  if (!org.value || saving.value) return
  confirmRemoval(`/organizations/${orgId}`, t('Delete group'),
    org.value.name + ' · ' + t('Networks') + ' (' + networks.value.length + '). ' +
    t('Networks will stay in My networks. Members will lose access through this group.'))
}

const addMemberOpen = ref(false)
const newMemberName = ref('')
const addingMember = ref(false)

const availableUsers = ref<string[]>([])
const loadingUsers = ref(false)
async function openMembers() {
  loadingUsers.value = true
  newMemberName.value = ''
  availableUsers.value = []
  addMemberOpen.value = true
  try {
    const { data } = await api.get<{ name: string }[]>('/users', { signal: requests.signal })
    const existing = new Set(org.value?.members.map(member => member.username))
    availableUsers.value = data.map(user => user.name).filter(name => !existing.has(name) && name !== auth.username)
  } catch (err) {
    addMemberOpen.value = false
    if (!requests.signal.aborted) toast.add({ severity: 'error', summary: t('Could not load users'), detail: t(errorMessage(err)), life: 5000 })
  } finally {
    loadingUsers.value = false
  }
}

async function addMember() {
  if (addingMember.value || !availableUsers.value.includes(newMemberName.value)) return
  addingMember.value = true
  try {
    await api.post(`/organizations/${orgId}/members`, { username: newMemberName.value })
    if (requests.signal.aborted) return
    addMemberOpen.value = false
    newMemberName.value = ''
    await load()
    toast.add({ severity: 'success', summary: t('Member added'), life: 3000 })
  } catch (err) {
    if (!requests.signal.aborted) toast.add({ severity: 'error', summary: t('Could not add member'), detail: t(errorMessage(err)), life: 5000 })
  } finally {
    addingMember.value = false
  }
}

function removeMember(member: OrgMember) {
  confirm.require({
    group: 'organization',
    message: t('Remove member') + ' · ' + member.username + '?',
    header: t('Remove member'),
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', outlined: true, label: t('Remove') },
    rejectProps: { severity: 'secondary', outlined: true, label: t('Cancel') },
    accept: async () => {
      await api.delete(`/organizations/${orgId}/members/${encodeURIComponent(member.username)}`)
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
          <p class="zp-page-subtitle">{{ auth.owner ? organizationCounts(org.members.length, networks.length) : t('View only') }}</p>
        </div>
      </div>

      <div v-if="incomplete" class="zp-row" role="alert">
        {{ t('Some networks could not be loaded.') }}
        <Button :label="t('Retry')" text @click="load" />
      </div>
      <Tabs class="zp-section-tabs" value="networks">
        <TabList>
          <Tab value="networks">{{ t('Networks') }}</Tab>
          <Tab v-if="auth.owner" value="members">{{ t('Members') }}</Tab>
          <Tab v-if="auth.owner" value="settings">{{ t('Settings') }}</Tab>
        </TabList>
        <TabPanels>
          <TabPanel value="networks">
            <div class="zp-row-between" style="margin-bottom: 12px">
              <span />
              <Button v-if="auth.owner" :label="t('Add network')" icon="pi pi-angle-down" iconPos="right"
                size="small" aria-haspopup="menu" @click="addMenu?.toggle($event)" />
            </div>
            <div class="zp-card" style="padding: 0">
              <div v-if="networks.length === 0 && !incomplete" class="zp-empty">
                <i class="pi pi-sitemap" style="font-size: 26px; opacity: 0.4" />
                <p>{{ t('No networks in this group yet.') }}</p>
              </div>
              <DataTable v-else-if="networks.length" :value="networks" @row-click="(e) => openNetwork(e.data)" row-hover style="cursor: pointer">
                <Column field="name" :header="t('Name')" />
                <Column v-if="auth.engines === 'both'" :header="t('Engine')">
                  <template #body="{ data }">{{ data.engine === 'amneziawg' ? 'AmneziaWG' : 'ZeroTier' }}</template>
                </Column>
                <Column v-if="networks.some(n => n.engine !== 'amneziawg')" field="nwid" :header="t('Network ID')">
                  <template #body="{ data }">
                    <span v-if="data.engine !== 'amneziawg'" class="zp-mono">{{ data.nwid }}</span>
                    <span v-else>—</span>
                  </template>
                </Column>
                <Column field="private" :header="t('Access')">
                  <template #body="{ data }">
                    <Tag :severity="data.private ? 'info' : 'warn'" :value="data.private ? t('Private') : t('Public')" />
                  </template>
                </Column>
                <Column field="memberCount" :header="t('Members')" />
                <Column v-if="auth.owner" header="" style="width: 50px">
                  <template #body="{ data }">
                    <Button icon="pi pi-ellipsis-v" text rounded aria-haspopup="menu" :disabled="saving"
                      :aria-label="t('Network actions') + ' · ' + data.name" @click.stop="showActions($event, data)" />
                  </template>
                </Column>
              </DataTable>
            </div>
          </TabPanel>

          <TabPanel v-if="auth.owner" value="members">
            <div class="zp-row-between" style="margin-bottom: 12px">
              <span />
              <Button v-if="auth.owner" :label="t('Add member')" icon="pi pi-plus" size="small" @click="openMembers" :disabled="loadingUsers" />
            </div>
            <div class="zp-card" style="padding: 0">
              <DataTable :value="org.members">
                <Column field="username" :header="t('Username')" />
                <Column field="role" :header="t('Role')">
                  <template #body="{ data }">
                    <Tag :severity="data.username === auth.username ? 'info' : 'secondary'"
                      :value="data.username === auth.username ? t('Owner') : t('View only')" />
                  </template>
                </Column>
                <Column v-if="auth.owner" header="" style="width: 50px">
                  <template #body="{ data }">
                    <Button v-if="data.username !== auth.username" icon="pi pi-trash" severity="danger" text rounded :aria-label="t('Remove member')" @click="removeMember(data)" />
                  </template>
                </Column>
              </DataTable>
            </div>
          </TabPanel>
          <TabPanel v-if="auth.owner" value="settings">
            <div class="zp-card group-settings">
              <div class="setting-row">
                <span id="group-label">{{ t('Group name') }}</span>
                <div v-if="!editingName" class="name-actions">
                  <strong>{{ org.name }}</strong>
                  <Button icon="pi pi-pencil" text rounded size="small" :aria-label="t('Rename group')"
                    :title="t('Rename group')" :disabled="saving" @click="editName" />
                </div>
                <form v-else ref="renameForm" class="name-actions" @submit.prevent="rename" @keydown.esc.prevent="editingName = false">
                  <InputText id="org-name" v-model="draftName" aria-labelledby="group-label" :disabled="saving" />
                  <Button type="submit" icon="pi pi-check" rounded size="small" :loading="saving"
                    :aria-label="t('Save name')" :title="t('Save name')" :disabled="!draftName.trim() || draftName.trim() === org.name" />
                  <Button type="button" icon="pi pi-times" text rounded size="small" :disabled="saving"
                    :aria-label="t('Cancel rename')" :title="t('Cancel rename')" @click="editingName = false" />
                </form>
              </div>
              <div class="setting-row">
                <span>{{ t('Group removal') }}</span>
                <Button type="button" severity="danger" outlined size="small" :label="t('Delete group')" :disabled="saving || editingName || incomplete" @click="deleteOrganization" />
              </div>
            </div>
          </TabPanel>
        </TabPanels>
      </Tabs>
    </template>

    <Menu v-if="auth.owner" ref="actions" :model="selected ? networkActions(selected) : []" popup />
    <Menu v-if="auth.owner" ref="addMenu" class="group-add-menu" :model="addActions" popup />
    <GroupNetworkDialog v-if="auth.owner && moving" :network="{ ...moving, groupId: orgId, organization: org?.name }"
      @close="moving = undefined" @changed="groupChanged" />
    <GroupNetworkDialog v-if="auth.owner && addingExisting && org" :group="org"
      @close="addingExisting = false" @changed="groupChanged" />

    <NetworkWizard v-if="auth.owner && createNetOpen" :org-id="orgId" @close="createNetOpen = false" @created="openNetwork" />

    <Dialog v-if="auth.owner" v-model:visible="addMemberOpen" :header="t('Add member')" modal style="width: min(420px, 94vw)">
      <div class="zp-field">
        <label for="newMemberName">{{ t('Username') }}</label>
        <Select inputId="newMemberName" v-model="newMemberName" fluid filter :options="availableUsers" :filterPlaceholder="t('Username')"
          :loading="loadingUsers" :placeholder="t('Select a user')" :emptyMessage="t('No users available')" />
        <small v-if="!loadingUsers && !availableUsers.length">{{ t('No users available') }}</small>
      </div>
      <p class="zp-page-subtitle">{{ t('This user can view the networks and devices in this group.') }}</p>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 10px">
        <Button :label="t('Cancel')" severity="secondary" outlined @click="addMemberOpen = false" />
        <Button :label="t('Add')" :disabled="!newMemberName" :loading="addingMember" @click="addMember" />
      </div>
    </Dialog>
  </div>
</template>

<style scoped>
/* PrimeVue places the popup on the body and flips its origin near the viewport edge. */
:global(.group-add-menu) { margin-top: 4px !important }
:global(.group-add-menu[style*="transform-origin: bottom"]) { margin-top: -4px !important }
.group-settings { padding-block: 0 }
.setting-row, .name-actions { display: flex; align-items: center; gap: 8px; min-width: 0 }
.setting-row { justify-content: space-between; padding-block: 16px; flex-wrap: wrap; gap: 12px }
.setting-row + .setting-row { border-top: 1px solid var(--p-content-border-color) }
.name-actions { max-width: 100% }
.name-actions strong { overflow-wrap: anywhere }
.name-actions input { min-width: 0; width: min(230px, 100%) }
.name-actions button { flex-shrink: 0 }
@media (max-width: 560px) {
  .setting-row { align-items: flex-start; flex-direction: column }
}
</style>

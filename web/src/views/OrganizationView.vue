<script setup lang="ts">
import { organizationCounts, t } from '../i18n'
import { onBeforeUnmount, onMounted, ref } from 'vue'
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
import NetworkWizard from '../components/NetworkWizard.vue'
import Tag from 'primevue/tag'
import Dialog from 'primevue/dialog'
import InputText from 'primevue/inputtext'
import Skeleton from 'primevue/skeleton'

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
const orgs = useOrgsStore()

const org = ref<Organization | null>(null)
const networks = ref<NetworkSummary[]>([])
const loading = ref(true)
const loadError = ref('')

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
    if (signal.aborted) return
    if (isAxiosError(err) && [403, 404].includes(err.response?.status ?? 0)) {
      org.value = null
      networks.value = []
      orgs.clear()
      void orgs.load().catch(() => { /* Keep inaccessible organizations out of the menu. */ })
    }
    loadError.value = t(errorMessage(err, 'Could not load organization'))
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
const addingMember = ref(false)

async function addMember() {
  if (!newMemberName.value) return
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
    message: `Remove ${member.username} from this organization?`,
    header: t('Remove member'),
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', label: t('Remove') },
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

      <Tabs class="zp-section-tabs" value="networks">
        <TabList>
          <Tab value="networks">{{ t('Networks') }}</Tab>
          <Tab v-if="auth.owner" value="members">{{ t('Members') }}</Tab>
        </TabList>
        <TabPanels>
          <TabPanel value="networks">
            <div class="zp-row-between" style="margin-bottom: 12px">
              <span />
              <Button v-if="auth.owner" :label="t('Add network')" icon="pi pi-plus" size="small" @click="createNetOpen = true" />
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
                <Column v-if="auth.owner" header="" style="width: 50px">
                  <template #body="{ data }">
                    <Button icon="pi pi-times" text rounded :aria-label="t('Remove from organization')" @click.stop="removeFromOrg(data)" />
                  </template>
                </Column>
              </DataTable>
            </div>
          </TabPanel>

          <TabPanel v-if="auth.owner" value="members">
            <div class="zp-row-between" style="margin-bottom: 12px">
              <span />
              <Button v-if="auth.owner" :label="t('Add member')" icon="pi pi-plus" size="small" @click="addMemberOpen = true" />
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
        </TabPanels>
      </Tabs>
    </template>

    <NetworkWizard v-if="auth.owner && createNetOpen" :org-id="orgId" @close="createNetOpen = false" @created="openNetwork" />

    <Dialog v-if="auth.owner" v-model:visible="addMemberOpen" :header="t('Add member')" modal style="width: 420px">
      <div class="zp-field">
        <label for="newMemberName">{{ t('Username') }}</label>
        <InputText id="newMemberName" v-model="newMemberName" fluid autofocus :placeholder="t('Existing Orbit username')" />
      </div>
      <p class="zp-page-subtitle">{{ t('This user can view the networks and devices in this organization.') }}</p>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 10px">
        <Button :label="t('Cancel')" severity="secondary" outlined @click="addMemberOpen = false" />
        <Button :label="t('Add')" :loading="addingMember" @click="addMember" />
      </div>
    </Dialog>
  </div>
</template>

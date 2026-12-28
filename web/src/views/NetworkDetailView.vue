<script setup lang="ts">
import { t } from '../i18n'
import { computed, onMounted, ref, watch } from 'vue'
import { isAxiosError } from 'axios'
import { useAuthStore } from '../stores/auth'
import { useOrgsStore } from '../stores/orgs'
import { useRouter } from 'vue-router'
import { useToast } from 'primevue/usetoast'
import { useConfirm } from 'primevue/useconfirm'
import { api, errorMessage } from '../api/client'
import AccordionPanel from 'primevue/accordionpanel'
import AccordionHeader from 'primevue/accordionheader'
import AccordionContent from 'primevue/accordioncontent'
import Dialog from 'primevue/dialog'
import { Copy } from '@lucide/vue'
import AwgDevices from '../components/AwgDevices.vue'
import NetworkActivity from '../components/NetworkActivity.vue'
import CopyValue from '../components/CopyValue.vue'
import SubnetSettings from '../components/SubnetSettings.vue'
import Tabs from 'primevue/tabs'
import TabList from 'primevue/tablist'
import Tab from 'primevue/tab'
import TabPanels from 'primevue/tabpanels'
import TabPanel from 'primevue/tabpanel'
import Button from 'primevue/button'
import InputText from 'primevue/inputtext'
import InputNumber from 'primevue/inputnumber'
import Checkbox from 'primevue/checkbox'
import Tag from 'primevue/tag'
import Skeleton from 'primevue/skeleton'
import { useMembers } from '../components/useMembers'
import NetworkMembers from '../components/NetworkMembers.vue'
import NetworkSettings from '../components/NetworkSettings.vue'
import NetworkAdvanced from '../components/NetworkAdvanced.vue'

const props = defineProps<{ id: string }>()
const router = useRouter()
const auth = useAuthStore()
const orgs = useOrgsStore()
const denied = ref(false)
const toast = useToast()
const confirm = useConfirm()

const network = ref<Record<string, any> | null>(null)
const awg = computed(() => network.value?.engine === 'amneziawg')
const controllerAddress = ref<string>()
const loading = ref(true)
const savingName = ref(false)
const editingName = ref(false)
const nameDraft = ref('')

const tab = ref('overview')
const invite = ref(false)
const address = ref('')
const adding = ref(false)
const list = useMembers(props.id)
const { udp, reload, stale, failed, lastUpdate } = list

function clearAccess() {
  network.value = null
  denied.value = true
  invite.value = false
  orgs.clear()
  if (auth.isAuthenticated) void orgs.load().catch(() => { /* Keep inaccessible organizations out of the menu. */ })
}
watch(list.denied, lost => { if (lost) clearAccess() })

async function copyNetworkId() {
  if (!network.value?.nwid) return
  try {
    await navigator.clipboard.writeText(network.value.nwid)
    toast.add({ severity: 'success', summary: t('Network ID copied'), life: 2200 })
  } catch {
    toast.add({ severity: 'warn', summary: t('Select and copy the text manually.'), life: 4000 })
  }
}

async function addMember() {
  const node = address.value.trim().toLowerCase()
  if (!/^[a-f0-9]{10}$/.test(node) || adding.value) return
  adding.value = true
  try {
    await api.patch(`/networks/${props.id}/members/${node}`, { authorized: true })
    invite.value = false
    await reload()
    toast.add({ severity: 'success', summary: t('Device authorized'), life: 2500 })
  } catch (err) {
    toast.add({ severity: 'error', summary: errorMessage(err), life: 5000 })
  } finally {
    adding.value = false
  }
}

async function load() {
  loading.value = true
  try {
    const [{ data: net }, { data: status }] = await Promise.all([
      api.get(`/networks/${props.id}`, { timeout: 25_000 }),
      auth.owner && !props.id.startsWith('awg-') ? api.get('/status', { timeout: 25_000 }) : { data: { address: props.id.slice(0, 10) } },
    ])
    denied.value = false
    network.value = net
    controllerAddress.value = status.address
    void reload()
  } catch (err) {
    if (isAxiosError(err) && [401, 403, 404].includes(err.response?.status ?? 0)) {
      clearAccess()
      return
    }
    toast.add({ severity: 'error', summary: t('Could not load network'), detail: t(errorMessage(err)), life: 5000 })
  } finally {
    loading.value = false
  }
}

onMounted(load)

async function patch(fields: Record<string, unknown>, successMessage?: string) {
  try {
    const { data } = await api.patch(`/networks/${props.id}`, fields)
    network.value = data
    if (successMessage) toast.add({ severity: 'success', summary: successMessage, life: 2500 })
  } catch (err) {
    toast.add({ severity: 'error', summary: t('Could not save change'), detail: t(errorMessage(err)), life: 5000 })
  }
}

function startEditName() {
  nameDraft.value = network.value?.name || ''
  editingName.value = true
}

async function saveName() {
  savingName.value = true
  await patch({ name: nameDraft.value })
  savingName.value = false
  editingName.value = false
}

function togglePrivate(value: boolean) {
  patch({ private: value }, value ? t('Network set to private') : t('Network set to public'))
}

function confirmDeleteNetwork() {
  if (!network.value) return
  confirm.require({
    message: `${t('Delete network permanently?')} ${awg.value ? network.value.name + ' · ' + network.value.routes[0].target : network.value.nwid}`,
    header: t('Delete network'),
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', outlined: true, label: t('Delete') },
    rejectProps: { severity: 'secondary', outlined: true, label: t('Cancel') },
    accept: async () => {
      try {
        await api.delete(`/networks/${props.id}`)
        toast.add({ severity: 'success', summary: t('Network deleted'), life: 3000 })
        router.push({ name: 'networks' })
      } catch (err) {
        toast.add({ severity: 'error', summary: t('Could not delete network'), detail: t(errorMessage(err)), life: 5000 })
      }
    },
  })
}
</script>

<template>
  <div class="zp-page">
    <Button :label="t('Back to networks')" icon="pi pi-arrow-left" text @click="router.push({ name: 'networks' })" style="margin-bottom: 10px; padding-left: 0" />

    <div v-if="loading">
      <Skeleton height="2.4rem" style="margin-bottom: 14px" />
      <Skeleton height="10rem" />
    </div>

    <div v-else-if="!network" class="zp-empty" role="alert">
      {{ denied ? t('access denied') : t('Could not load network') }}
      <Button :label="t('Retry')" text @click="load" />
    </div>

    <template v-else>
      <div class="zp-page-header">
        <div>
          <div class="zp-row network-title" :class="{ editing: editingName }">
            <template v-if="!editingName">
              <h1>{{ network.name || t('(unnamed)') }}</h1>
              <span v-if="!auth.owner" class="zp-page-subtitle">{{ t('View only') }}</span>
              <Button v-else icon="pi pi-pencil" text rounded size="small" :aria-label="t('Rename network')" @click="startEditName" />
            </template>
            <template v-else>
              <div class="zp-row">
                <InputText v-model="nameDraft" style="height: 44px; min-width: 0; width: min(230px, 50vw)" @keyup.enter="saveName" />
                <Button icon="pi pi-check" :loading="savingName" rounded size="small" :aria-label="t('Save name')" @click="saveName" />
                <Button icon="pi pi-times" text rounded size="small" :aria-label="t('Cancel rename')" @click="editingName = false" />
              </div>
            </template>
            <Tag :severity="network.private ? 'info' : 'warn'" :value="network.private ? t('Private') : t('Public')" />
          </div>
          <div v-if="!awg" class="zp-row zp-page-subtitle" style="gap: 2px">
            <span class="zp-mono" style="user-select: all">{{ network.nwid }}</span>
            <Button text rounded :aria-label="t('Copy network ID')" :title="t('Copy network ID')" @click="copyNetworkId">
              <template #icon><Copy :size="16" aria-hidden="true" /></template>
            </Button>
          </div>
        </div>
      </div>

      <Tabs class="zp-section-tabs" v-model:value="tab">
        <TabList scrollable>
          <Tab value="overview">{{ t('Overview') }}</Tab>
          <Tab value="members">{{ t('Members') }}</Tab>
          <Tab v-if="auth.owner && !awg" value="settings">{{ t('Subnet settings') }}</Tab>
          <Tab v-if="auth.owner" value="advanced">{{ t('Advanced') }}</Tab>
        </TabList>
        <div v-if="stale && (tab === 'overview' || tab === 'members')" class="zp-row status-notice" role="alert">
          <span>
            {{ failed ? t('Could not load members') : t('Device status unavailable') }}
            <template v-if="lastUpdate"> · {{ t('Last successful update') }} {{ lastUpdate }}</template>
          </span>
          <Button text size="small" :label="t('Retry')" :disabled="list.loading.value" :aria-busy="list.loading.value" @click="reload" />
        </div>
        <TabPanels>
          <TabPanel value="overview">
            <div v-if="awg" class="zp-card">
              <p class="zp-card-title">{{ t('Access') }}</p>
              <p>{{ t('Devices in this network can communicate with each other by IPv4.') }}</p>
              <p v-if="auth.owner && udp && !stale" class="zp-page-subtitle">
                {{ t('All AmneziaWG networks since server start') }} · UDP {{ udp.port }} ·
                {{ t('Packets received') }} {{ udp.rx }} · {{ t('Packets sent') }} {{ udp.tx }}
              </p>
            </div>
            <div v-else-if="auth.owner" class="zp-card">
              <p class="zp-card-title">{{ t('Access') }}</p>
              <div class="zp-row">
                <Checkbox :model-value="!!network.private" binary input-id="privateToggle" @update:model-value="togglePrivate" />
                <label for="privateToggle">
                  {{ t('Enable access control (private). Devices must be authorized to join.') }}
                </label>
              </div>
            </div>

            <NetworkActivity :awg-subnet="awg ? network.routes[0].target : undefined" :list="list" :controller-address="controllerAddress" @members="tab = 'members'" />
            <Button v-if="auth.owner && !awg && !network.ipAssignmentPools?.length" :label="t('Set up a subnet')" icon="pi pi-arrow-right" @click="tab = 'settings'" />
          </TabPanel>

          <TabPanel value="members">
            <AwgDevices v-if="awg" :network-id="id" :subnet="network.routes[0].target" :list="list" />
            <NetworkMembers v-else :editable="auth.owner" :list="list" :network-id="id" :controller-address="controllerAddress" @add="address = ''; invite = true" />
          </TabPanel>

          <TabPanel v-if="auth.owner && !awg" value="settings">
            <SubnetSettings :network="network" :network-id="id" @updated="network = $event" @manual="tab = 'advanced'" />
          </TabPanel>

          <TabPanel v-if="auth.owner" value="advanced">
            <div v-if="awg" class="zp-card">
              <p class="zp-card-title">{{ t('Danger zone') }}</p>
              <Button :label="t('Delete network')" icon="pi pi-trash" severity="danger" outlined @click="confirmDeleteNetwork" />
            </div>
            <NetworkSettings v-else :network-id="id" :network="network" @updated="load">
              <AccordionPanel value="parameters">
                <AccordionHeader>{{ t('Network parameters') }}</AccordionHeader>
                <AccordionContent>
                  <div class="zp-field">
                    <label>MTU</label>
                    <InputNumber :model-value="network.mtu" :use-grouping="false" fluid @update:model-value="(v) => patch({ mtu: v })" />
                  </div>
                  <div class="zp-field" style="margin-bottom: 0">
                    <label>{{ t('Multicast recipient limit') }}</label>
                    <InputNumber :model-value="network.multicastLimit" :use-grouping="false" fluid @update:model-value="(v) => patch({ multicastLimit: v })" />
                  </div>
                </AccordionContent>
              </AccordionPanel>
              <NetworkAdvanced :network="network" />
              <AccordionPanel value="danger" class="danger-zone">
                <AccordionHeader>{{ t('Danger zone') }}</AccordionHeader>
                <AccordionContent>
                  <Button :label="t('Delete network')" icon="pi pi-trash" severity="danger" outlined @click="confirmDeleteNetwork" />
                </AccordionContent>
              </AccordionPanel>
            </NetworkSettings>
          </TabPanel>
        </TabPanels>
      </Tabs>
      <Dialog v-if="auth.owner && network.engine !== 'amneziawg'" v-model:visible="invite" modal :header="t('Add member')" style="width: min(460px, 94vw)">
        <p>{{ t('In ZeroTier on your device, select Join Network and enter the network ID:') }}</p>
        <CopyValue :value="id" />
        <p>{{ t('Then approve the request in the Members tab.') }}</p>
        <div class="zp-field">
          <label for="node">{{ t('Or grant access directly by Node ID') }}</label>
          <InputText id="node" v-model.trim="address" placeholder="a1b2c3d4e5" />
        </div>
        <Button :label="t('Allow access')" :disabled="!/^[a-f0-9]{10}$/i.test(address)" :loading="adding" @click="addMember" />
      </Dialog>
    </template>
  </div>
</template>

<style scoped>
.status-notice { flex-wrap: wrap; margin-top: 12px; color: var(--zp-relay-text); font-size: 13px }
.network-title { gap: 10px }
.network-title.editing { flex-wrap: wrap }
.network-title > :deep(.p-tag), .network-title > :deep(.p-button) { flex-shrink: 0 }
.network-title h1 { margin: 0; overflow-wrap: anywhere }

.danger-zone { margin-top: 16px }
.danger-zone :deep(.p-accordionheader) { color: var(--zp-remove-hover) }
</style>

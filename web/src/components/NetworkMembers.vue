<script setup lang="ts">
import { t } from '../i18n'
import Menu from 'primevue/menu'
import Dialog from 'primevue/dialog'
import { computed, reactive, ref, watch } from 'vue'
import { useToast } from 'primevue/usetoast'
import { useConfirm } from 'primevue/useconfirm'
import { api, errorMessage } from '../api/client'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import InputText from 'primevue/inputtext'
import Checkbox from 'primevue/checkbox'
import Skeleton from 'primevue/skeleton'
import type { Member, MemberList } from './useMembers'
import StatusPill from './StatusPill.vue'

const props = defineProps<{ networkId: string; controllerAddress?: string; list: MemberList; editable: boolean }>()

defineEmits<{ add: [] }>()

const toast = useToast()
const confirm = useConfirm()
const { members, loading, loaded, stale, reload } = props.list

const pageSize = 25
const page = ref(0)
const search = ref('')
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return members.value
  return members.value.filter(m => m.address.includes(query) ||
    m.name?.toLowerCase().includes(query) || m.ipAssignments?.some(ip => ip.toLowerCase().includes(query)))
})
const pages = computed(() => Math.ceil(filtered.value.length / pageSize))
const visible = computed(() => filtered.value.slice(page.value * pageSize, (page.value + 1) * pageSize))
watch(search, () => { page.value = 0 })
watch(pages, n => { page.value = Math.max(0, Math.min(page.value, n - 1)) })

async function patchMember(member: Member, fields: Partial<Member>) {
  try {
    await api.patch(`/networks/${props.networkId}/members/${member.address}`, fields)
    // A background refresh may have replaced this row while the write was pending.
    const current = members.value.find(m => m.address === member.address)
    if (current) Object.assign(current, fields)
    if (loading.value) void reload()
  } catch (err) {
    toast.add({ severity: 'error', summary: t('Could not update member'), detail: t(errorMessage(err)), life: 5000 })
    await reload()
  }
}

function onToggleAuthorized(member: Member) {
  patchMember(member, { authorized: member.authorized })
}

const actions = ref()
const selected = ref<Member>()
const advanced = ref(false)
const bridge = ref(false)
const saving = ref(false)
const menuItems = computed(() => [
  { label: t('Device settings'), icon: 'pi pi-sliders-h', command: () => {
    bridge.value = !!selected.value!.activeBridge
    advanced.value = true
  } },
  { separator: true },
  { label: t('Remove member'), icon: 'pi pi-trash', command: () => confirmDelete(selected.value!) },
])

function showActions(event: Event, member: Member) {
  selected.value = member
  actions.value.show(event)
}

async function saveBridge() {
  const member = selected.value!
  saving.value = true
  try {
    await api.patch('/networks/' + props.networkId + '/members/' + member.address, { activeBridge: bridge.value })
    const current = members.value.find(m => m.address === member.address)
    if (current) current.activeBridge = bridge.value
    if (loading.value) void reload()
    advanced.value = false
  } catch (e) {
    toast.add({ severity: 'error', summary: t('Could not update member'), detail: t(errorMessage(e)), life: 5000 })
  } finally { saving.value = false }
}

// Keep edits out of the polling snapshot until the controller accepts them.
const drafts = reactive(new Map<string, string>())
const nameTimers = new Map<string, number>()
function onNameInput(member: Member, value: string | undefined) {
  const { address } = member
  const name = value ?? ''
  drafts.set(address, name)
  clearTimeout(nameTimers.get(address))
  const timer = window.setTimeout(async () => {
    await patchMember(member, { name })
    if (nameTimers.get(address) === timer) {
      drafts.delete(address)
      nameTimers.delete(address)
    }
  }, 500)
  nameTimers.set(address, timer)
}

function confirmDelete(member: Member) {
  confirm.require({
    message: `${t('Remove from this network?')} ${member.address}`,
    header: t('Remove member'),
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', outlined: true, label: t('Remove') },
    rejectProps: { severity: 'secondary', outlined: true, label: t('Cancel') },
    accept: async () => {
      try {
        clearTimeout(nameTimers.get(member.address))
        nameTimers.delete(member.address)
        drafts.delete(member.address)
        await api.delete(`/networks/${props.networkId}/members/${member.address}`)
        await reload()
        toast.add({ severity: 'success', summary: t('Member removed'), life: 3000 })
      } catch (err) {
        toast.add({ severity: 'error', summary: t('Could not remove member'), detail: t(errorMessage(err)), life: 5000 })
      }
    },
  })
}
</script>

<template>
  <div class="zp-card" style="padding: 0">
    <div class="members-header">
      <p class="zp-card-title">{{ t('Members') }}<template v-if="loaded"> ({{ members.length }})</template></p>
      <InputText v-if="members.length > pageSize || search" v-model="search" class="member-search" size="small"
        type="search" :placeholder="t('Search by name, address or IP')" :aria-label="t('Search by name, address or IP')" />
      <Button v-if="editable" class="add-member" size="small" icon="pi pi-plus" :label="t('Add member')" @click="$emit('add')" />
    </div>

    <div v-if="!loaded && loading" style="padding: 18px 22px">
      <Skeleton height="2.2rem" v-for="i in 3" :key="i" style="margin-bottom: 10px" />
    </div>

    <div v-else-if="loaded && !stale && members.length === 0" class="zp-empty">
      <i class="pi pi-users" style="font-size: 26px; opacity: 0.4" />
      <p>{{ t('No members yet. Join this network from a device to see it here.') }}</p>
    </div>

    <div v-else-if="loaded && search && !filtered.length" class="zp-empty">{{ t('No matching devices') }}</div>

    <DataTable v-else-if="visible.length" :value="visible" data-key="address" style="margin-top: 8px">
      <Column field="name" :header="t('Name')">
        <template #body="{ data }">
          <span v-if="!editable">{{ data.name || t('(unnamed)') }}</span>
          <InputText v-else :model-value="drafts.get(data.address) ?? data.name" size="small" :placeholder="t('(unnamed)')"
            @update:model-value="onNameInput(data, $event)" />
        </template>
      </Column>
      <Column field="address" :header="t('Address')">
        <template #body="{ data }"><span class="zp-mono">{{ data.address }}</span></template>
      </Column>
      <Column :header="t('Authorized')" style="width: 100px">
        <template #body="{ data }">
          <span v-if="!editable">{{ data.authorized ? t('Yes') : t('No') }}</span>
          <Checkbox v-else v-model="data.authorized" binary @change="onToggleAuthorized(data)" />
        </template>
      </Column>
      <Column :header="t('IP assignment')">
        <template #body="{ data }">
          <span class="zp-mono">{{ (data.ipAssignments || []).join(', ') || '—' }}</span>
        </template>
      </Column>
      <Column :header="t('Status')" style="width: 150px">
        <template #body="{ data }">
          <span v-if="!data.authorized && data.address !== controllerAddress" class="zp-page-subtitle">{{ t('Awaiting approval') }}</span>
          <StatusPill v-else :stale="stale" :peer="data.peer" :is-controller="data.address === controllerAddress" />
        </template>
      </Column>
      <Column v-if="editable" header="" style="width: 50px">
        <template #body="{ data }">
          <Button icon="pi pi-ellipsis-v" severity="secondary" text rounded aria-haspopup="menu"
            :aria-label="t('Device actions') + ' · ' + (data.name || data.address)" @click="showActions($event, data)" />
        </template>
      </Column>
    </DataTable>
    <div v-if="pages > 1" class="member-pages zp-row">
      <Button text icon="pi pi-angle-left" :aria-label="t('Previous')" :disabled="page === 0" @click="page--" />
      <span aria-live="polite">{{ t('Page') }} {{ page + 1 }} / {{ pages }}</span>
      <Button text icon="pi pi-angle-right" :aria-label="t('Next')" :disabled="page + 1 >= pages" @click="page++" />
    </div>
    <Menu v-if="editable" ref="actions" :model="menuItems" popup />
    <Dialog v-if="editable" v-model:visible="advanced" :header="t('Device settings')" modal :style="{ width: 'min(440px, 94vw)' }" :closable="!saving" :close-on-escape="!saving">
      <p class="zp-mono">{{ [selected?.name, selected?.address].filter(Boolean).join(' · ') }}</p>
      <label class="zp-row"><Checkbox v-model="bridge" binary :disabled="saving" /> {{ t('Allow Ethernet bridging') }}</label>
      <p class="zp-page-subtitle">{{ t('Only for devices with a bridge configured in the operating system. This does not share routed networks.') }}</p>
      <template #footer>
        <Button :label="t('Cancel')" text :disabled="saving" @click="advanced = false" />
        <Button :label="t('Save')" :loading="saving" :disabled="bridge === !!selected?.activeBridge" @click="saveBridge" />
      </template>
    </Dialog>
  </div>
</template>

<style scoped>
.members-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  padding: 14px 16px 0;
}
.zp-card-title { margin: 0 }
.member-search { width: min(270px, 100%); margin-left: auto }
.member-pages { justify-content: center; padding: 6px; color: var(--zp-text-muted); font-size: 13px }
.add-member { min-height: 34px }
@media (max-width: 540px) {
  .member-search { width: 100% }
  .add-member { width: 100%; min-height: 44px }
}
</style>

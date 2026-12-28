<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, errorMessage } from '../api/client'
import { t } from '../i18n'
import { useOrgsStore } from '../stores/orgs'
import Dialog from 'primevue/dialog'
import Select from 'primevue/select'
import InputText from 'primevue/inputtext'
import Button from 'primevue/button'

interface Network { engine?: string; routes?: { target: string }[]; nwid: string; name: string; organization?: string; groupId?: string }
const props = defineProps<{ network?: Network; group?: { id: string; name: string }; create?: boolean }>()
const emit = defineEmits<{ close: []; changed: [] }>()
const groups = useOrgsStore()
const free = ref<Network[]>([])
const selected = ref('')
const name = ref('')
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const network = computed(() => props.network ?? free.value.find(item => item.nwid === selected.value))
const target = computed(() => props.group ?? groups.organizations.find(item => item.id === selected.value))
const choices = computed(() => groups.organizations.filter(item => item.id !== props.network?.groupId))
const heading = computed(() => props.create ? t('Create group') : props.group ? t('Select existing network')
  : props.network?.groupId ? t('Move to another group') : t('Add to group'))
const label = (item: Network) => [
  item.name || t('(unnamed)'),
  item.engine === 'amneziawg' ? item.routes?.[0]?.target : item.nwid,
].filter(Boolean).join(' · ')

async function loadOptions() {
  error.value = ''
  loading.value = true
  selected.value = ''
  try {
    if (props.group) {
      free.value = (await api.get<Network[]>('/networks')).data
    } else if (!props.create) {
      await groups.load(true)
    }
  } catch (err) {
    error.value = t(errorMessage(err, 'Could not load networks'))
  } finally {
    loading.value = false
  }
}
onMounted(loadOptions)

async function save() {
  const net = network.value
  if (!net || loading.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    if (props.create) {
      if (!name.value.trim()) return
      await groups.create(name.value.trim(), net.nwid)
    } else {
      const group = target.value
      if (!group || group.id === net.groupId) return
      await api.post('/organizations/' + encodeURIComponent(group.id) + '/networks/' + net.nwid, null,
        { params: { from: net.groupId ?? '' } })
    }
    emit('changed')
  } catch (err) {
    error.value = t(errorMessage(err, 'Could not save changes'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Dialog visible modal :header="heading" :closable="!saving" :closeOnEscape="!saving"
    style="width: min(460px, 94vw)" @update:visible="emit('close')">
    <form @submit.prevent="save">
      <p v-if="props.network" class="network">{{ label(props.network) }}</p>
      <div v-if="create" class="zp-field">
        <label for="group-name">{{ t('Group name') }}</label>
        <InputText id="group-name" v-model="name" autofocus fluid :disabled="saving" />
      </div>
      <p v-else-if="loading" role="status">{{ t('Loading…') }}</p>
      <template v-else-if="group">
        <Select v-if="free.length" v-model="selected" :options="free" :optionLabel="label" optionValue="nwid"
          :aria-label="t('Network')" :placeholder="t('Select a network')" filter fluid :disabled="saving" />
        <p v-else-if="!error">{{ t('All networks already belong to groups.') }}</p>
      </template>
      <Select v-else v-model="selected" :options="choices" optionLabel="name" optionValue="id"
        :placeholder="t('Select a group')" :emptyMessage="t('Create another group first')" :aria-label="t('Group')" fluid :disabled="saving" />
      <p v-if="network?.organization">{{ t('Current group') }} · {{ network.organization }}</p>
      <p v-if="network?.groupId" class="zp-page-subtitle">{{ t('Group members will lose access to this network in Orbit.') }}</p>
      <p v-if="!create && target" class="zp-page-subtitle group-access">
        <strong>{{ target.name }}</strong> — {{ t('group members will see this network and its devices in Orbit.') }}
      </p>
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 16px">
        <Button type="button" :label="t('Cancel')" severity="secondary" outlined :disabled="saving" @click="emit('close')" />
        <Button v-if="error && !selected && !create" type="button" :label="t('Retry')" @click="loadOptions" />
        <Button v-else type="submit" :label="t(create ? 'Create group' : network?.groupId ? 'Move' : 'Add')"
          :disabled="loading || !network || (create ? !name.trim() : !target)" :loading="saving" />
      </div>
    </form>
  </Dialog>
</template>

<style scoped>
.network { overflow-wrap: anywhere; margin: 0 0 1rem }
.group-access { margin-top: 12px; line-height: 1.45; overflow-wrap: anywhere }
</style>

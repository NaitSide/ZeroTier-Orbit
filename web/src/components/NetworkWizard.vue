<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useToast } from 'primevue/usetoast'
import Button from 'primevue/button'
import Dialog from 'primevue/dialog'
import InputText from 'primevue/inputtext'
import Select from 'primevue/select'
import { t } from '../i18n'
import { api, errorMessage } from '../api/client'
import { useAuthStore } from '../stores/auth'
import { masks, subnetPlan } from './subnet'

const props = defineProps<{ firstRun?: boolean; orgId?: string }>()
const emit = defineEmits<{ close: []; created: [network: { nwid: string }] }>()
const toast = useToast()
const auth = useAuthStore()
const engines = [{ label: 'ZeroTier', value: 'zerotier' }, { label: 'AmneziaWG', value: 'amneziawg' }]
const engine = ref(auth.engines === 'amneziawg' ? 'amneziawg' : 'zerotier')
const awg = computed(() => engine.value === 'amneziawg')
const name = ref('orbit_net')
const address = ref('')
const prefix = ref(24)
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const plan = computed(() => subnetPlan(address.value, prefix.value))

async function suggest() {
  error.value = ''
  loading.value = true
  try {
    const { data } = await api.get('/subnet-suggestion')
    address.value = data.subnet.split('/')[0]
    prefix.value = 24
  } catch (e) {
    error.value = errorMessage(e)
  } finally { loading.value = false }
}
onMounted(suggest)

async function create() {
  if (!plan.value || saving.value || loading.value || !name.value.trim()) return
  saving.value = true
  error.value = ''
  try {
    const { data } = await api.post('/networks', { engine: engine.value, name: name.value.trim(), subnet: plan.value.target })
    if (props.orgId) {
      try {
        await api.post('/organizations/' + encodeURIComponent(props.orgId) + '/networks/' + data.nwid, null, { params: { from: '' } })
      } catch {
        toast.add({ severity: 'warn', summary: t('Network created but not assigned to the group.'), life: 7000 })
        emit('created', data)
        emit('close')
        return
      }
    }
    toast.add({ severity: 'success', summary: t('Network created'), life: 2500 })
    emit('created', data)
    emit('close')
  } catch (e) {
    error.value = errorMessage(e)
  } finally { saving.value = false }
}
</script>

<template>
  <Dialog :visible="true" modal :header="firstRun ? t('Create your first network') : t('Create network')"
    :style="{ width: 'min(510px, 94vw)' }" :closable="!saving" :close-on-escape="!saving" @update:visible="emit('close')">
    <form @submit.prevent="create">
      <div v-if="auth.engines === 'both'" class="zp-field">
        <label for="wizard-engine">{{ t('Network engine') }}</label>
        <Select v-model="engine" input-id="wizard-engine" :options="engines" option-label="label" option-value="value" fluid :disabled="saving" @change="error = ''" />
      </div>
      <p class="hint"><i class="pi pi-lock" /> {{ awg ? t('AmneziaWG uses a separate profile and a fixed IP for each device.') : t('Private network. You approve each device.') }}</p>
      <div class="zp-field">
        <label for="wizard-name">{{ t('Network name') }}</label>
        <InputText id="wizard-name" v-model="name" autofocus :disabled="saving" fluid :placeholder="t('e.g. sample_net')" @focus="($event.target as HTMLInputElement).select()" />
      </div>
      <div class="fields">
        <div class="zp-field">
          <label for="wizard-address">{{ t('Network address') }}</label>
          <InputText id="wizard-address" v-model="address" placeholder="10.0.77.0" fluid :disabled="loading || saving" @input="error = ''" />
        </div>
        <div class="zp-field">
          <label for="wizard-mask">{{ t('Subnet mask') }}</label>
          <Select v-model="prefix" input-id="wizard-mask" :options="masks" option-label="label" option-value="bits" fluid :disabled="loading || saving" @change="error = ''" />
        </div>
      </div>
      <div class="preview" aria-live="polite">
        <span v-if="loading">{{ t('Loading…') }}</span>
        <template v-else-if="plan">
          <strong>{{ plan.target }}</strong>
          <small>{{ awg ? t('Device addresses') : t('Automatic addresses') }}</small>
          <span class="zp-mono">{{ awg ? plan.gateway : plan.pool.ipRangeStart }} – {{ plan.pool.ipRangeEnd }}</span>
          <small v-if="!awg">{{ t('Reserved for the gateway') }} · {{ plan.gateway }}</small>
        </template>
        <span v-else>{{ t('Enter a private IPv4 address, for example 10.143.0.0.') }}</span>
      </div>
      <p class="hint">{{ t('Avoid ranges used by your local router or VPN.') }}</p>
      <div v-if="error" role="alert">{{ t(error) }}
        <Button type="button" :label="t('Suggest a subnet')" text size="small" @click="suggest" />
      </div>
      <div class="zp-row actions">
        <Button type="button" :label="firstRun ? t('Later') : t('Cancel')" severity="secondary" outlined :disabled="saving" @click="emit('close')" />
        <Button type="submit" :label="t('Create')" :loading="saving" :disabled="loading || !plan || !name.trim()" />
      </div>
    </form>
  </Dialog>
</template>

<style scoped>
.fields { display: grid; grid-template-columns: minmax(0,1fr) minmax(0,1.15fr); gap: 12px }
.preview { display: grid; gap: 6px; background: var(--zp-bg); border: 1px solid var(--zp-border); padding: 14px; border-radius: 9px }
.preview small, .hint { color: var(--zp-text-muted); font-size: 13px; line-height: 1.5 }
.hint { margin: 0 0 16px }
.preview + .hint { margin-top: 10px }
.hint i { margin-right: 4px; font-size: 12px }
.actions { justify-content: flex-end; margin-top: 20px }
[role=alert] { color: var(--p-red-500); font-size: 13px }
@media (max-width: 470px) { .fields { grid-template-columns: 1fr; gap: 0 } }
</style>

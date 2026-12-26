<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import Button from 'primevue/button'
import InputText from 'primevue/inputtext'
import Select from 'primevue/select'
import { t } from '../i18n'
import { api, errorMessage } from '../api/client'

interface Gateway { configured: boolean; healthy: boolean; network: string; gateway: string; warning?: boolean }
interface Choice { id: string; name: string }

const emit = defineEmits<{ busy: [value: boolean] }>()
const state = ref<Gateway>()
const choices = ref<Choice[]>([])
const selected = ref('')
const loading = ref(false)
const pending = ref(false)
const saving = ref(false)
const password = ref('')
const error = ref('')
const warning = ref(false)
const enabled = computed(() => !!state.value?.configured)
const status = computed(() => !enabled.value ? 'Off' : state.value?.healthy ? 'On' : 'Check configuration')

async function refresh() {
  loading.value = true
  error.value = ''
  pending.value = false
  password.value = ''
  try {
    const { data } = await api.get<{ state: Gateway; networks: Choice[] }>('/gateway')
    state.value = data.state
    choices.value = data.networks
    selected.value = data.state.network || data.networks[0]?.id || ''
  } catch (e) {
    state.value = undefined
    error.value = errorMessage(e)
  } finally { loading.value = false }
}
onMounted(refresh)

async function apply() {
  if (!password.value || !selected.value || saving.value || !pending.value) return
  saving.value = true
  emit('busy', true)
  error.value = ''
  warning.value = false
  try {
    const { data } = await api.post<Gateway>('/gateway', {
      action: enabled.value ? 'disable' : 'enable', network: selected.value, password: password.value,
    }, { headers: { 'X-Orbit-Action': 'gateway' } })
    state.value = data
    warning.value = !!data.warning
    pending.value = false
    if (!data.configured) await refresh()
  } catch (e) {
    const reason = errorMessage(e)
    if (reason !== 'Incorrect password.') await refresh()
    error.value = reason
  } finally {
    password.value = ''
    saving.value = false
    emit('busy', false)
  }
}
</script>

<template>
  <div class="gateway">
    <div class="zp-row-between">
      <span>{{ t('IPv4 internet access via this server') }}</span>
      <Button icon="pi pi-refresh" :aria-label="t('Refresh')" text rounded size="small" :loading="loading" :disabled="saving" @click="refresh" />
    </div>
    <p v-if="error" role="alert">{{ t(error) }}</p>
    <p v-if="warning" role="alert">{{ t('Check the default route. A previous or manually changed route was preserved.') }}</p>
    <template v-if="state && !loading">
      <div class="summary">
        <div>
          <strong :class="{ healthy: state.healthy }">{{ t(status) }}</strong>
          <div v-if="enabled" class="zp-mono">{{ state.gateway }}</div>
        </div>
        <button type="button" class="switch" role="switch" :aria-label="t('Internet gateway')" :aria-checked="enabled"
          :disabled="saving || !selected || pending" @click="pending = true; error = ''"><span /></button>
      </div>
      <div class="zp-field">
        <label for="gateway-network">{{ t('Private network') }}</label>
        <div v-if="enabled">{{ choices.find(n => n.id === selected)?.name }} <span class="zp-mono">{{ selected }}</span></div>
        <Select v-else-if="choices.length" v-model="selected" input-id="gateway-network" fluid :options="choices"
          :option-label="(n: Choice) => n.name + ' · ' + n.id" option-value="id" :disabled="pending" />
        <p v-else>{{ t('Create a private network first.') }}</p>
      </div>
      <p>{{ t('All approved devices in this network can use the gateway. Enable Allow Default Route Override only on the devices you choose.') }}</p>
      <p>{{ t('IPv6 and DNS are unchanged. Turn off the client option before disabling the gateway.') }}</p>
      <form v-if="pending" @submit.prevent="apply">
        <p>{{ enabled ? t('Stop forwarding and restore the previous route?') : t('Join this server to the network, enable IPv4 forwarding and NAT, and publish the default route?') }}</p>
        <label for="gateway-pass">{{ t('Current password') }}</label>
        <InputText id="gateway-pass" v-model="password" type="password" autocomplete="current-password" fluid :disabled="saving" autofocus />
        <div class="zp-row">
          <Button type="button" severity="secondary" outlined :label="t('Cancel')" :disabled="saving" @click="pending = false; password = ''; error = ''" />
          <Button type="submit" :label="enabled ? t('Disable') : t('Enable')" :disabled="!password" :loading="saving" />
        </div>
      </form>
    </template>
  </div>
</template>

<style scoped>
.gateway { font-size: 14px; overflow-wrap: anywhere }
p { font-size: 13px; line-height: 1.5; color: var(--zp-text-muted) }
p[role=alert] { color: var(--p-red-500) }
.summary { display: flex; align-items: center; justify-content: space-between; padding: 14px; margin: 8px 0 16px; border-radius: 10px; background: var(--zp-bg); border: 1px solid var(--zp-border) }
.healthy { color: var(--zp-online-text) }
.switch { background: var(--p-surface-400); border: none; cursor: pointer; border-radius: 20px; width: 44px; height: 24px; padding: 3px; flex-shrink: 0 }
.switch span { display: block; width: 18px; height: 18px; border-radius: 50%; background: white }
.switch[aria-checked=true] { background: var(--zp-language) }
.switch[aria-checked=true] span { transform: translateX(20px) }
.switch:disabled { opacity: .6; cursor: default }
form { border-top: 1px solid var(--zp-border) }
form p { color: var(--zp-text) }
form label { display: block; margin-bottom: 6px }
form .zp-row { margin-top: 14px; justify-content: flex-end }
</style>

<script setup lang="ts">
import { computed, ref } from 'vue'
import Select from 'primevue/select'
import Button from 'primevue/button'
import { useToast } from 'primevue/usetoast'
import { api, errorMessage } from '../api/client'
import { t } from '../i18n'

const props = defineProps<{ network: Record<string, any>; networkId: string }>()
const emit = defineEmits<{ updated: [data: Record<string, any>]; manual: [] }>()
const toast = useToast()
const saving = ref(false)
const suggestions = ['10.143.0.0', '10.186.0.0', '172.27.0.0', '192.168.164.0']
const address = ref(suggestions[0]!)
const prefix = ref(24)

function dotted(n: number) {
  return [24, 16, 8, 0].map(bits => (n >>> bits) & 255).join('.')
}

const masks = Array.from({ length: 15 }, (_, i) => {
  const bits = i + 16
  return { bits, label: dotted(2 ** 32 - 2 ** (32 - bits)) + ' (/' + bits + ')' }
})

function ipv4(net: Record<string, any>) {
  const routes = (net.routes ?? []).filter((r: any) => r.target?.includes('.'))
  const pools = (net.ipAssignmentPools ?? []).filter((p: any) => p.ipRangeStart?.includes('.'))
  return { routes, pools, configured: !!(routes.length || pools.length) }
}
const current = computed(() => ipv4(props.network))
const preview = computed(() => {
  const parts = address.value?.trim().split('.')
  if (parts?.length !== 4 || parts.some(x => !/^(0|[1-9][0-9]{0,2})$/.test(x) || +x > 255)) return
  const [a, b] = parts.map(Number)
  if (!(a === 10 || (a === 172 && b! >= 16 && b! <= 31) || (a === 192 && b === 168))) return
  const size = 2 ** (32 - prefix.value)
  const ip = parts.reduce((sum, octet) => sum * 256 + Number(octet), 0)
  const base = ip - ip % size
  return {
    target: dotted(base) + '/' + prefix.value,
    gateway: dotted(base + 1),
    pool: { ipRangeStart: dotted(base + 2), ipRangeEnd: dotted(base + size - 2) },
    count: size - 3,
  }
})

async function apply() {
  const plan = preview.value
  if (!plan || current.value.configured || saving.value) return
  saving.value = true
  try {
    const url = '/networks/' + props.networkId
    const { data: latest } = await api.get(url)
    if (ipv4(latest).configured) {
      emit('updated', latest)
      return
    }
    const { data } = await api.patch(url, {
      routes: [...(latest.routes ?? []), { target: plan.target, via: null }],
      ipAssignmentPools: [...(latest.ipAssignmentPools ?? []), plan.pool],
      v4AssignMode: { ...latest.v4AssignMode, zt: true },
    })
    emit('updated', data)
    toast.add({ severity: 'success', summary: t('Subnet configured'), life: 2500 })
  } catch (err) {
    toast.add({ severity: 'error', summary: t('Could not save change'), detail: errorMessage(err), life: 5000 })
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="zp-card">
    <p class="zp-card-title">{{ t('IPv4 subnet') }}</p>
    <template v-if="current.configured">
      <p>{{ t('This network already has IPv4 settings. Edit them in Advanced.') }}</p>
      <div class="addresses">
        <div v-for="r in current.routes" :key="r.target">
          <span>{{ t('Route') }}</span>
          <strong class="zp-mono">{{ r.target }} {{ r.via ? '→ ' + r.via : '' }}</strong>
        </div>
        <div v-for="p in current.pools" :key="p.ipRangeStart">
          <span>{{ t('Address range') }}</span>
          <strong class="zp-mono">{{ p.ipRangeStart }} – {{ p.ipRangeEnd }}</strong>
        </div>
      </div>
      <p>{{ network.v4AssignMode?.zt ? t('Automatic assignment enabled') : t('Automatic assignment disabled') }}</p>
      <Button outlined :label="t('Advanced')" @click="emit('manual')" />
    </template>
    <template v-else>
      <p>{{ t('Choose a private subnet or enter your own. Avoid ranges used by your LAN or another VPN.') }}</p>
      <div class="fields">
        <div class="zp-field">
          <label for="subnet">{{ t('Network address') }}</label>
          <Select input-id="subnet" v-model="address" editable :options="suggestions" :disabled="saving" />
        </div>
        <div class="zp-field">
          <label for="mask">{{ t('Subnet mask') }}</label>
          <Select input-id="mask" v-model="prefix" :options="masks" option-label="label" option-value="bits" :disabled="saving" />
        </div>
      </div>
      <div aria-live="polite">
        <template v-if="preview">
          <div class="addresses">
            <div><span>{{ t('IPv4 subnet') }}</span><strong class="zp-mono">{{ preview.target }}</strong></div>
            <div>
              <span>{{ t('Automatic addresses') }} ({{ preview.count }})</span>
              <strong class="zp-mono">{{ preview.pool.ipRangeStart }} – {{ preview.pool.ipRangeEnd }}</strong>
            </div>
            <div><span>{{ t('Reserved for the gateway') }}</span><span class="zp-mono">{{ preview.gateway }}</span></div>
          </div>
          <small>{{ t('Orbit will add the route and enable automatic IPv4 assignment.') }}</small>
        </template>
        <p v-else>{{ t('Enter a private IPv4 address, for example 10.143.0.0.') }}</p>
      </div>
      <Button style="margin-top: 18px" :label="t('Apply subnet')" :disabled="!preview" :loading="saving" @click="apply" />
    </template>
  </div>
</template>
<style scoped>
.addresses {
  display: grid;
  gap: 5px;
  margin: 18px 0 10px;
  line-height: 1.5;
}
.addresses > div { display: grid; grid-template-columns: minmax(210px, 34%) 1fr; gap: 8px }
.addresses > div > :first-child, small { color: var(--zp-text-muted); font-size: 13px }
.zp-mono { color: var(--p-primary-700); overflow-wrap: anywhere }
@media (max-width: 800px) {
  .addresses > div { grid-template-columns: 1fr; gap: 2px }
  .addresses { gap: 10px }
}
.fields { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr)); gap: 12px }
</style>

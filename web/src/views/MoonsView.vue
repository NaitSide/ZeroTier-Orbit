<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api/client'
import { t } from '../i18n'
import CopyValue from '../components/CopyValue.vue'
import SelectButton from 'primevue/selectbutton'
import Button from 'primevue/button'

interface Moon { id: string; endpoint: string; file: string }
const moons = ref<Moon[]>([])
const loading = ref(false)
const initial = ref(true)
const failed = ref(false)
const folders = {
  Windows: 'C:\\ProgramData\\ZeroTier\\One\\moons.d\\',
  macOS: '/Library/Application Support/ZeroTier/One/moons.d/',
}
const platform = ref<keyof typeof folders>('Windows')

function formatEndpoint(endpoint: string) {
  const [host, port] = endpoint.split('/')
  if (!host || !port) return endpoint
  return host.includes(':') ? `[${host}]:${port}` : `${host}:${port}`
}

async function load() {
  if (loading.value) return
  loading.value = true
  try {
    moons.value = (await api.get<Moon[]>('/moons')).data
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    initial.value = false
    loading.value = false
  }
}
onMounted(load)
</script>

<template>
  <div class="zp-page">
    <div class="zp-page-header">
      <h1>{{ t('Moons and planets') }}</h1>
      <Button outlined icon="pi pi-refresh" :aria-label="t('Refresh')" :loading="loading" @click="load" />
    </div>
    <div class="zp-card">
      <p class="zp-card-title">Moon</p>
      <p>{{ t('A Moon helps devices find each other. It does not grant network access.') }}</p>
      <p v-if="initial" role="status">{{ t('Loading…') }}</p>
      <p v-else-if="failed && !moons.length" role="alert">{{ t('Could not load Moon data. Check the Orbit installation.') }}</p>
      <p v-else-if="!moons.length">{{ t('No Moon file available. On the controller, open installer → 4, then refresh this page.') }}</p>
      <p v-if="failed && moons.length" role="alert">{{ t('Could not load Moon data. Check the Orbit installation.') }}</p>
      <section v-for="moon in moons" :key="moon.id">
        <div class="moon-details">
          <CopyValue label="Moon ID" :value="moon.id" />
          <CopyValue :label="t('Moon address (IP:port)')" :value="formatEndpoint(moon.endpoint)" />
        </div>
        <Button as="a" icon="pi pi-download" :label="t('Download .moon')"
          :href="'data:application/octet-stream;base64,' + moon.file" :download="'000000' + moon.id + '.moon'" />
      </section>
    </div>
    <div class="zp-card">
      <p class="zp-card-title">{{ t('Connect a device to a Moon') }}</p>
      <SelectButton v-model="platform" :options="Object.keys(folders)" :allow-empty="false" />
      <ol>
        <li>{{ t('Install ZeroTier One and download the .moon file.') }}</li>
        <li>{{ t('With administrator privileges, create this folder if missing and copy the file without renaming it.') }}
          <CopyValue :key="platform" :value="folders[platform]" />
        </li>
        <li>{{ platform === 'Windows' ? t('Restart the ZeroTier One service in services.msc.') : t('Restart your Mac.') }}</li>
        <li>{{ t('In an administrator terminal, check that the Moon ID appears in the list.') }}
          <CopyValue :value="platform === 'Windows' ? 'zerotier-cli listmoons' : 'sudo zerotier-cli listmoons'" />
        </li>
      </ol>
    </div>
    <div class="zp-card">
      <p class="zp-card-title">{{ t('Planets') }}</p>
      <p>{{ t('ZeroTier uses its default root servers automatically. A Moon supplements them.') }}</p>
    </div>
  </div>
</template>

<style scoped>
.moon-details { display: grid; gap: 12px; margin-bottom: 12px }
li { margin-block: 12px; line-height: 1.55 }
</style>

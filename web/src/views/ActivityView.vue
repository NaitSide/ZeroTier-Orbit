<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { isAxiosError } from 'axios'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { language, t } from '../i18n'
import { api } from '../api/client'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import Tag from 'primevue/tag'
import Skeleton from 'primevue/skeleton'

interface ActivityEntry {
  time: string
  user: string
  action: string
  target: string
  detail?: string
}

const router = useRouter()
const auth = useAuthStore()
const requests = new AbortController()
const failed = ref(false)
const entries = ref<ActivityEntry[]>([])
const loading = ref(true)

async function load() {
  loading.value = true
  failed.value = false
  try {
    const { data } = await api.get<ActivityEntry[]>('/activity?limit=100', { signal: requests.signal })
    entries.value = data
  } catch (err) {
    if (requests.signal.aborted) return
    if (isAxiosError(err) && err.response?.status === 401) {
      auth.username = null
      await router.replace({ name: 'login', query: { redirect: router.currentRoute.value.fullPath } })
      return
    }
    failed.value = true
  } finally {
    loading.value = false
  }
}
onMounted(load)
onBeforeUnmount(() => requests.abort())

function actionLabel(action: string) {
  const label = t(action)
  return label.charAt(0).toUpperCase() + label.slice(1)
}

function formatTime(iso: string) {
  return new Date(iso).toLocaleString(language.value === 'ru' ? 'ru-RU' : 'en-GB')
}
</script>

<template>
  <div class="zp-page">
    <div class="zp-page-header">
      <div>
        <h1>{{ t('Activity') }}</h1>
        <p class="zp-page-subtitle">{{ t('Last 100 changes made in Orbit') }}</p>
      </div>
      <Button icon="pi pi-refresh" text rounded :aria-label="t('Refresh')" :disabled="loading" @click="load" />
    </div>

    <div class="zp-card" style="padding: 0">
      <div v-if="loading" style="padding: 20px">
        <Skeleton height="1.8rem" v-for="i in 6" :key="i" style="margin-bottom: 8px" />
      </div>
      <div v-else-if="failed" class="zp-empty" role="alert">{{ t('Could not load activity') }}</div>
      <div v-else-if="entries.length === 0" class="zp-empty">
        <i class="pi pi-history" style="font-size: 26px; opacity: 0.4" />
        <p>{{ t('Nothing has happened yet.') }}</p>
      </div>
      <DataTable v-else :value="entries" size="small">
        <Column :header="t('When')" style="width: 170px">
          <template #body="{ data }"><span class="zp-mono" style="font-size: 12px">{{ formatTime(data.time) }}</span></template>
        </Column>
        <Column field="user" :header="t('User')">
          <template #body="{ data }"><Tag severity="secondary" :value="data.user" /></template>
        </Column>
        <Column field="action" :header="t('Action')">
          <template #body="{ data }">{{ actionLabel(data.action) }}</template>
        </Column>
        <Column field="target" :header="language === 'ru' ? 'Объект' : 'Target'" />
        <Column field="detail" :header="t('Detail')">
          <template #body="{ data }"><span class="zp-mono" style="font-size: 12px">{{ data.detail }}</span></template>
        </Column>
      </DataTable>
    </div>
  </div>
</template>

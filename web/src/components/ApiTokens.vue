<script setup lang="ts">
import { KeyRound } from '@lucide/vue'
import { t, language } from '../i18n'
import { onMounted, ref } from 'vue'
import { useToast } from 'primevue/usetoast'
import { useConfirm } from 'primevue/useconfirm'
import { api, errorMessage } from '../api/client'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import Dialog from 'primevue/dialog'
import InputText from 'primevue/inputtext'
import InputNumber from 'primevue/inputnumber'
import Checkbox from 'primevue/checkbox'
import Message from 'primevue/message'
import Tag from 'primevue/tag'

interface ApiToken {
  id: string
  name: string
  last4: string
  readOnly: boolean
  createdAt: string
  expiresAt?: string
  lastUsedAt?: string
}

const toast = useToast()
const confirm = useConfirm()

const tokens = ref<ApiToken[]>([])
const loading = ref(true)

const createOpen = ref(false)
const newName = ref('')
const newReadOnly = ref(false)
const newExpiresInDays = ref<number | null>(null)
const creating = ref(false)

const createdOpen = ref(false)
const createdToken = ref('')

async function load() {
  loading.value = true
  try {
    const { data } = await api.get<ApiToken[]>('/tokens')
    tokens.value = data
  } catch (err) {
    toast.add({ severity: 'error', summary: t('Could not load tokens'), detail: t(errorMessage(err)), life: 5000 })
  } finally {
    loading.value = false
  }
}
onMounted(load)

async function createToken() {
  if (creating.value || !newName.value.trim()) return
  creating.value = true
  try {
    const { data } = await api.post('/tokens', {
      name: newName.value,
      readOnly: newReadOnly.value,
      expiresInDays: newExpiresInDays.value ?? 0,
    })
    createOpen.value = false
    newName.value = ''
    newReadOnly.value = false
    newExpiresInDays.value = null
    createdToken.value = data.token
    createdOpen.value = true
    await load()
  } catch (err) {
    toast.add({ severity: 'error', summary: t('Could not create token'), detail: t(errorMessage(err)), life: 5000 })
  } finally {
    creating.value = false
  }
}

async function copyToken() {
  try {
    await navigator.clipboard.writeText(createdToken.value)
    toast.add({ severity: 'success', summary: t('Copied'), life: 2000 })
  } catch {
    // Clipboard access can fail silently (permissions, insecure
    // context, ...); the token stays visible to copy by hand.
  }
}

function confirmRevoke(token: ApiToken) {
  confirm.require({
    message: t('Revoke “{name}”? Clients using this token will lose access immediately.').replace('{name}', () => token.name),
    header: t('Revoke token'),
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', outlined: true, label: t('Revoke') },
    rejectProps: { severity: 'secondary', outlined: true, label: t('Cancel') },
    accept: async () => {
      try {
        await api.delete(`/tokens/${token.id}`)
        await load()
        toast.add({ severity: 'success', summary: t('Token revoked'), life: 3000 })
      } catch (err) {
        toast.add({ severity: 'error', summary: t('Could not revoke token'), detail: t(errorMessage(err)), life: 5000 })
      }
    },
  })
}

function formatDate(iso?: string) {
  return iso ? new Date(iso).toLocaleString(language.value) : t('Never')
}
</script>

<template>
  <div class="zp-card" style="padding: 0">
    <div class="zp-row-between" style="padding: 18px 22px 0">
      <p class="zp-card-title" style="margin-bottom: 4px">{{ t('API tokens') }}</p>
      <Button :label="t('New token')" icon="pi pi-plus" size="small" @click="createOpen = true" />
    </div>
    <p class="zp-page-subtitle" style="padding: 10px 22px 14px; margin: 0">
      {{ t('Use a token to access the REST API or connect an MCP client to /mcp without signing in through a browser.') }}
    </p>

    <div v-if="!loading && tokens.length === 0" class="zp-empty">
      <KeyRound :size="32" aria-hidden="true" />
      <p>{{ t('No API tokens yet.') }}</p>
    </div>

    <DataTable v-else :value="tokens" :loading="loading" data-key="id" table-style="min-width: 680px" style="margin-top: 8px">
      <Column field="name" :header="t('Name')" />
      <Column :header="t('Token')">
        <template #body="{ data }"><span class="zp-mono" style="white-space: nowrap">ztpanel_…{{ data.last4 }}</span></template>
      </Column>
      <Column :header="t('Scope')">
        <template #body="{ data }">
          <Tag :value="t(data.readOnly ? 'Read-only' : 'Read/write')" :severity="data.readOnly ? 'info' : 'secondary'" />
        </template>
      </Column>
      <Column :header="t('Expires')">
        <template #body="{ data }">{{ data.expiresAt ? formatDate(data.expiresAt) : t('No expiry') }}</template>
      </Column>
      <Column :header="t('Created')">
        <template #body="{ data }">{{ formatDate(data.createdAt) }}</template>
      </Column>
      <Column :header="t('Last used')">
        <template #body="{ data }">{{ formatDate(data.lastUsedAt) }}</template>
      </Column>
      <Column header="" style="width: 50px">
        <template #body="{ data }">
          <Button icon="pi pi-trash" severity="danger" text rounded :aria-label="t('Revoke token')" @click="confirmRevoke(data)" />
        </template>
      </Column>
    </DataTable>

    <Dialog v-model:visible="createOpen" :header="t('New API token')" modal :close-button-props="{ 'aria-label': t('Close') }" style="width: min(420px, 94vw)">
      <div class="zp-field">
        <label for="newTokenName">{{ t('Name') }}</label>
        <InputText id="newTokenName" v-model="newName" fluid autofocus :placeholder="t('e.g. Claude Desktop')" @keyup.enter="createToken" />
      </div>
      <div class="zp-field">
        <label for="newTokenExpiry">{{ t('Expires in (days)') }}</label>
        <InputNumber input-id="newTokenExpiry" v-model="newExpiresInDays" fluid :min="0" :placeholder="t('No expiry')" />
      </div>
      <div class="zp-row" style="gap: 8px; margin-top: 4px">
        <Checkbox v-model="newReadOnly" input-id="newTokenReadOnly" binary />
        <label for="newTokenReadOnly" style="cursor: pointer">
          {{ t('Read-only access. The client can view data but cannot change it.') }}
        </label>
      </div>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 10px">
        <Button :label="t('Cancel')" severity="secondary" outlined @click="createOpen = false" />
        <Button :label="t('Create')" :loading="creating" @click="createToken" />
      </div>
    </Dialog>

    <Dialog v-model:visible="createdOpen" @hide="createdToken = ''" :header="t('Token created')" modal style="width: min(520px, 92vw)" :closable="false">
      <Message severity="warn" :closable="false" style="margin-bottom: 14px">
        {{ t('Copy the token now. It will only be shown once.') }}
      </Message>
      <div class="zp-field">
        <label>{{ t('Token') }}</label>
        <div class="zp-row">
          <InputText :model-value="createdToken" readonly fluid class="zp-mono" />
          <Button icon="pi pi-copy" :aria-label="t('Copy token')" @click="copyToken" />
        </div>
      </div>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 10px">
        <Button :label="t('Done')" @click="createdOpen = false" />
      </div>
    </Dialog>
  </div>
</template>

<script setup lang="ts">
import Skeleton from 'primevue/skeleton'
import { t } from '../i18n'
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useToast } from 'primevue/usetoast'
import { useConfirm } from 'primevue/useconfirm'
import { api, errorMessage } from '../api/client'
import { useAuthStore } from '../stores/auth'
import DataTable from 'primevue/datatable'
import Column from 'primevue/column'
import Button from 'primevue/button'
import Dialog from 'primevue/dialog'
import InputText from 'primevue/inputtext'
import { KeySquare, Trash2 } from '@lucide/vue'
import PasswordForm from '../components/PasswordForm.vue'
import PasswordField from '../components/PasswordField.vue'
import Checkbox from 'primevue/checkbox'
import Tag from 'primevue/tag'

interface PanelUser {
  name: string
  mustChangePassword: boolean
}

const requests = new AbortController()
onBeforeUnmount(() => requests.abort())
const toast = useToast()
const confirm = useConfirm()
const auth = useAuthStore()

const users = ref<PanelUser[]>([])
const loading = ref(true)

const createOpen = ref(false)
const newName = ref('')
const newPassword = ref('')
const creating = ref(false)

const ownPasswordOpen = ref(false)
const resetOpen = ref(false)
const resetTarget = ref<PanelUser | null>(null)
const resetPassword = ref('')
const resetForceChange = ref(true)
const resetting = ref(false)

async function load() {
  loading.value = true
  try {
    const { data } = await api.get<PanelUser[]>('/users', { signal: requests.signal })
    users.value = data
  } catch (err) {
    if (requests.signal.aborted || !auth.isAuthenticated) return
    toast.add({ severity: 'error', summary: t('Could not load users'), detail: t(errorMessage(err)), life: 5000 })
  } finally {
    loading.value = false
  }
}
onMounted(load)

async function createUser() {
  creating.value = true
  try {
    await api.post('/users', { name: newName.value, password: newPassword.value })
    createOpen.value = false
    newName.value = ''
    newPassword.value = ''
    await load()
    toast.add({ severity: 'success', summary: t('User created'), life: 3000 })
  } catch (err) {
    toast.add({ severity: 'error', summary: t('Could not create user'), detail: t(errorMessage(err)), life: 5000 })
  } finally {
    creating.value = false
  }
}

function openReset(user: PanelUser) {
  resetTarget.value = user
  resetPassword.value = ''
  resetForceChange.value = true
  resetOpen.value = true
}

async function submitReset() {
  if (!resetTarget.value) return
  resetting.value = true
  try {
    await api.post(`/users/${encodeURIComponent(resetTarget.value.name)}/password`, {
      password: resetPassword.value,
      mustChangePassword: resetForceChange.value,
    })
    resetOpen.value = false
    await load()
    toast.add({ severity: 'success', summary: t('Password updated'), life: 3000 })
  } catch (err) {
    toast.add({ severity: 'error', summary: t('Could not set password'), detail: t(errorMessage(err)), life: 5000 })
  } finally {
    resetting.value = false
  }
}

function confirmDelete(user: PanelUser) {
  confirm.require({
    message: t('Delete user “{name}”? This cannot be undone.').replace('{name}', () => user.name),
    header: t('Delete user'),
    icon: 'pi pi-exclamation-triangle',
    acceptProps: { severity: 'danger', outlined: true, label: t('Delete') },
    rejectProps: { severity: 'secondary', outlined: true, label: t('Cancel') },
    accept: async () => {
      try {
        await api.delete(`/users/${encodeURIComponent(user.name)}`)
        await load()
        toast.add({ severity: 'success', summary: t('User deleted'), life: 3000 })
      } catch (err) {
        toast.add({ severity: 'error', summary: t('Could not delete user'), detail: t(errorMessage(err)), life: 5000 })
      }
    },
  })
}
</script>

<template>
  <div>
    <div class="zp-row-between" style="margin-bottom: 14px">
      <p class="zp-page-subtitle" style="margin: 0">{{ t('Add a user to a group to share its networks.') }}</p>
      <Button :label="t('Add user')" icon="pi pi-plus" @click="createOpen = true" />
    </div>

    <div class="zp-card" style="padding: 0">
      <div v-if="loading && !users.length" role="status" :aria-label="t('Loading…')" style="padding: 16px">
        <Skeleton height="2.4rem" />
      </div>
      <DataTable v-else :value="users" :aria-busy="loading">
        <template #empty>{{ t('No users found.') }}</template>
        <Column field="name" :header="t('Username')" />
        <Column :header="t('Role')">
          <template #body="{ data }">{{ data.name === auth.username ? t('Owner') : t('View only') }}</template>
        </Column>
        <Column :header="t('Status')">
          <template #body="{ data }">
            <Tag v-if="data.mustChangePassword" severity="warn" :value="t('Must change password')" />
            <Tag v-else severity="success" :value="t('Active')" />
          </template>
        </Column>
        <Column v-if="auth.owner" header="" style="width: 120px">
          <template #body="{ data }">
            <div style="display: flex; align-items: center; gap: 4px">
              <Button v-if="data.name === auth.username" text rounded
                :aria-label="t('Update password')" :title="t('Update password')" @click="ownPasswordOpen = true">
                <template #icon><KeySquare :size="18" aria-hidden="true" /></template>
              </Button>
              <Button v-else text rounded
                :aria-label="t('Set password')" :title="t('Set password')" @click="openReset(data)">
                <template #icon><KeySquare :size="18" aria-hidden="true" /></template>
              </Button>
              <Button
                severity="danger"
                text
                rounded
                :aria-label="t('Delete user')" :title="t('Delete user')"
                :disabled="data.name === auth.username"
                @click="confirmDelete(data)">
                <template #icon><Trash2 :size="19" aria-hidden="true" /></template>
              </Button>
            </div>
          </template>
        </Column>
      </DataTable>
    </div>

    <Dialog v-model:visible="ownPasswordOpen" :header="t('Change password')" modal
      style="width: min(440px, 94vw)" :close-button-props="{ 'aria-label': t('Close') }">
      <PasswordForm prefix="own-" @updated="ownPasswordOpen = false" />
    </Dialog>

    <Dialog v-model:visible="createOpen" @hide="newPassword = ''" :header="t('Add user')" modal
      style="width: min(420px, 94vw)" :close-button-props="{ 'aria-label': t('Close') }">
      <div class="zp-field">
        <label for="newUserName">{{ t('Username') }}</label>
        <InputText id="newUserName" v-model="newName" autocomplete="username" fluid autofocus />
      </div>
      <div class="zp-field">
        <label for="newUserPassword">{{ t('Initial password') }}</label>
        <PasswordField input-id="newUserPassword" v-model="newPassword" autocomplete="new-password" />
        <small>{{ t('The user will need to change this password at first sign-in.') }}</small>
      </div>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 10px">
        <Button :label="t('Cancel')" severity="secondary" outlined @click="createOpen = false" />
        <Button :label="t('Create')" :loading="creating" @click="createUser" />
      </div>
    </Dialog>

    <Dialog v-model:visible="resetOpen" @hide="resetPassword = ''" :header="t('Set password')" modal
      style="width: min(420px, 94vw)" :close-button-props="{ 'aria-label': t('Close') }">
      <p class="zp-page-subtitle" style="margin-top: 0">{{ t('Username') }} · {{ resetTarget?.name }}</p>
      <div class="zp-field">
        <label for="resetPassword">{{ t('New password') }}</label>
        <PasswordField input-id="resetPassword" v-model="resetPassword" autocomplete="new-password" />
      </div>
      <div class="zp-row">
        <Checkbox v-model="resetForceChange" binary input-id="forceChange" />
        <label for="forceChange">{{ t('Require password change on next login') }}</label>
      </div>
      <div class="zp-row" style="justify-content: flex-end; margin-top: 14px">
        <Button :label="t('Cancel')" severity="secondary" outlined @click="resetOpen = false" />
        <Button :label="t('Save')" :loading="resetting" @click="submitReset" />
      </div>
    </Dialog>
  </div>
</template>

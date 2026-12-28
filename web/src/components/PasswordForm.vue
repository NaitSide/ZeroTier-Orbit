<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useToast } from 'primevue/usetoast'
import { api, errorMessage } from '../api/client'
import { useAuthStore } from '../stores/auth'
import Password from 'primevue/password'
import Button from 'primevue/button'
import Message from 'primevue/message'
import { t } from '../i18n'

const { prefix } = defineProps<{ prefix: string }>()

const emit = defineEmits<{ updated: [] }>()
const router = useRouter()
const toast = useToast()
const auth = useAuthStore()

const forced = auth.mustChangePassword
const currentPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const error = ref('')
const saving = ref(false)

async function submit() {
  if (saving.value) return
  error.value = ''
  if (newPassword.value.length < 8) {
    error.value = 'Password must be at least 8 characters'
    return
  }
  if (newPassword.value !== confirmPassword.value) {
    error.value = 'Passwords do not match'
    return
  }

  saving.value = true
  try {
    await api.post('/me/password', { currentPassword: currentPassword.value, newPassword: newPassword.value })
    if (auth.mustChangePassword) await auth.checkSession()
    toast.add({ severity: 'success', summary: t('Password updated'), life: 3000 })
    emit('updated')
    if (forced) router.push({ name: 'networks' })
    currentPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
  } catch (err) {
    error.value = errorMessage(err, 'Could not update password')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <form @submit.prevent="submit">
    <Message v-if="forced" severity="info" :closable="false" style="margin-bottom: 16px">
      {{ t('Set a new password to continue.') }}
    </Message>
    <Message v-if="error" severity="error" :closable="false" style="margin-bottom: 16px">{{ t(error) }}</Message>

    <div class="zp-field">
      <label :for="prefix + 'currentPassword'">{{ t('Current password') }}</label>
      <Password :input-id="prefix + 'currentPassword'" v-model="currentPassword" :feedback="false" toggle-mask fluid autocomplete="current-password" />
    </div>
    <div class="zp-field">
      <label :for="prefix + 'newPassword'">{{ t('New password') }}</label>
      <Password :input-id="prefix + 'newPassword'" v-model="newPassword" :feedback="false" toggle-mask fluid autocomplete="new-password" />
    </div>
    <div class="zp-field">
      <label :for="prefix + 'confirmPassword'">{{ t('Confirm new password') }}</label>
      <Password :input-id="prefix + 'confirmPassword'" v-model="confirmPassword" :feedback="false" toggle-mask fluid autocomplete="new-password" />
    </div>

    <Button type="submit" :label="t('Update password')" :loading="saving" />
  </form>
</template>

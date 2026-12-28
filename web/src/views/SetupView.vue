<script setup lang="ts">
import { t } from '../i18n'
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useSetupStore } from '../stores/setup'
import { useAuthStore } from '../stores/auth'
import { api, errorMessage } from '../api/client'
import AuthLayout from '../components/AuthLayout.vue'
import InputText from 'primevue/inputtext'
import Password from 'primevue/password'
import Button from 'primevue/button'
import Message from 'primevue/message'

const router = useRouter()
const setup = useSetupStore()
const auth = useAuthStore()

const username = ref('')
const password = ref('')
const confirmPassword = ref('')
const error = ref('')
const saving = ref(false)

async function handleSubmit() {
  error.value = ''
  if (!username.value) {
    error.value = t('Choose a username')
    return
  }
  if (password.value.length < 8) {
    error.value = t('Password must be at least 8 characters')
    return
  }
  if (password.value !== confirmPassword.value) {
    error.value = t('Passwords do not match')
    return
  }

  saving.value = true
  try {
    const { data } = await api.post('/setup', { username: username.value, password: password.value })
    auth.username = data.username
    auth.owner = data.role === 'owner'
    auth.version = data.version
    auth.engines = data.engines ?? 'zerotier'
    auth.mustChangePassword = false
    auth.checked = true
    setup.markDone()
    router.push({ name: 'networks' })
  } catch (err) {
    error.value = errorMessage(err, t('Could not finish setup'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <AuthLayout class="setup" :subtitle="t('Create new administrator account')" @submit="handleSubmit">
    <Message v-if="error" severity="error" :closable="false" class="auth-error">{{ t(error) }}</Message>

    <div class="zp-field">
      <label for="setupUsername">{{ t('Admin username') }}</label>
      <InputText id="setupUsername" v-model="username" autofocus fluid autocomplete="username" />
    </div>

    <div class="zp-field">
      <label for="setupPassword">{{ t('Admin password') }}</label>
      <Password id="setupPassword" v-model="password" toggle-mask fluid autocomplete="new-password"
        :prompt-label="t('Enter a password')" :weak-label="t('Weak')"
        :medium-label="t('Medium')" :strong-label="t('Strong')" />
    </div>

    <div class="zp-field">
      <label for="setupConfirmPassword">{{ t('Confirm password') }}</label>
      <Password id="setupConfirmPassword" v-model="confirmPassword" :feedback="false" toggle-mask fluid autocomplete="new-password" />
    </div>

    <Button type="submit" :label="t('Finish setup')" :loading="saving" fluid />
  </AuthLayout>
</template>

<style scoped>
.setup { --auth-card-width: 380px }

.auth-error {
  margin-bottom: 16px;
}
</style>

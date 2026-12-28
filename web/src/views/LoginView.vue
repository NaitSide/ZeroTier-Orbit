<script setup lang="ts">
import { t } from '../i18n'
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import AuthLayout from '../components/AuthLayout.vue'
import InputText from 'primevue/inputtext'
import PasswordField from '../components/PasswordField.vue'
import Button from 'primevue/button'
import Message from 'primevue/message'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()

const username = ref('')
const password = ref('')
const error = ref('')
const loading = ref(false)

async function handleSubmit() {
  error.value = ''
  loading.value = true
  const result = await auth.login(username.value, password.value)
  loading.value = false

  if (!result.ok) {
    error.value = result.message
    return
  }

  if (auth.mustChangePassword) {
    router.push({ name: 'account', query: { forced: '1' } })
    return
  }

  const redirect = (route.query.redirect as string) || '/'
  router.push(redirect)
}
</script>

<template>
  <AuthLayout :subtitle="t('Sign in to manage your networks')" @submit="handleSubmit">
    <Message v-if="error" severity="error" :closable="false" class="auth-error">{{ t(error) }}</Message>

    <div class="zp-field">
      <label for="username">{{ t('Username') }}</label>
      <InputText id="username" v-model="username" autofocus fluid autocomplete="username" />
    </div>

    <div class="zp-field">
      <label for="password">{{ t('Password') }}</label>
      <PasswordField input-id="password" v-model="password" autocomplete="current-password" />
    </div>

    <Button type="submit" :label="t('Sign in')" :loading="loading" fluid />
  </AuthLayout>
</template>

<style scoped>
.auth-error {
  margin-bottom: 16px;
}
</style>

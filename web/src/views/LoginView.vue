<script setup lang="ts">
import { language, setLanguage, t } from '../i18n'
import { darkTheme, toggleTheme } from '../theme'
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import InputText from 'primevue/inputtext'
import Password from 'primevue/password'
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
  <div class="auth-wrap">
    <form class="auth-card" @submit.prevent="handleSubmit">
      <div class="auth-brand">
        <img src="/favicon.svg" width="32" height="32" alt="" />
        <span>Orbit</span>
      </div>
      <p class="auth-subtitle">{{ t('Sign in to manage your ZeroTier network controller') }}</p>

      <Message v-if="error" severity="error" :closable="false" class="auth-error">{{ t(error) }}</Message>

      <div class="zp-field">
        <label for="username">{{ t('Username') }}</label>
        <InputText id="username" v-model="username" autofocus fluid autocomplete="username" />
      </div>

      <div class="zp-field">
        <label for="password">{{ t('Password') }}</label>
        <Password input-id="password" v-model="password" :feedback="false" toggle-mask fluid autocomplete="current-password">
          <template #showicon="{ toggleCallback }">
            <button type="button" class="mask-toggle p-password-toggle-mask-icon" :aria-label="t('Show password')" @click="toggleCallback">
              <i class="pi pi-eye" aria-hidden="true" />
            </button>
          </template>
          <template #hideicon="{ toggleCallback }">
            <button type="button" class="mask-toggle p-password-toggle-mask-icon" :aria-label="t('Hide password')" @click="toggleCallback">
              <i class="pi pi-eye-slash" aria-hidden="true" />
            </button>
          </template>
        </Password>
      </div>

      <Button type="submit" :label="t('Sign in')" :loading="loading" fluid />
    </form>
    <div class="auth-controls">
      <div role="group" :aria-label="t('Language')">
        <button type="button" lang="ru" aria-label="Русский" :aria-pressed="language === 'ru'" @click="setLanguage('ru')">RU</button>
        <span aria-hidden="true">|</span>
        <button type="button" lang="en" aria-label="English" :aria-pressed="language === 'en'" @click="setLanguage('en')">EN</button>
      </div>
      <button type="button" :aria-label="darkTheme ? t('Light theme') : t('Dark theme')" @click="toggleTheme">
        <i :class="darkTheme ? 'pi pi-sun' : 'pi pi-moon'" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.auth-wrap {
  min-height: 100vh;
  min-height: 100dvh;
  display: grid;
  grid-template-rows: 1fr auto 1fr;
  justify-items: center;
  padding: 18px;
  background: var(--zp-bg);
}

.auth-controls, .auth-controls [role="group"] {
  display: flex;
  align-items: center;
}
.auth-controls {
  grid-row: 3;
  align-self: start;
  margin-top: 10px;
  gap: 6px;
  color: var(--zp-text-muted);
  font-size: 13px;
}
.auth-controls button {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border: 0;
  border-radius: 5px;
  font: inherit;
  color: inherit;
  background: transparent;
  cursor: pointer;
}
.auth-controls button[aria-pressed="true"] { color: var(--zp-text); font-weight: 700 }
.auth-controls button[lang] {
  width: 30px;
  margin-inline: 3px;
}
.auth-controls button:hover { color: var(--zp-text); background: var(--zp-border) }
.auth-controls button:focus-visible { outline: 2px solid var(--p-primary-color) }

.auth-card {
  grid-row: 2;
  width: 100%;
  max-width: 360px;
  background: var(--zp-surface);
  border: 1px solid var(--zp-border);
  border-radius: 12px;
  box-shadow: var(--zp-shadow);
  padding: 34px 30px;
}

.auth-card :deep(input:is(:-webkit-autofill, :autofill)) {
  box-shadow: inset 0 0 0 1000px var(--p-inputtext-background);
  -webkit-text-fill-color: var(--p-inputtext-color);
  caret-color: var(--p-inputtext-color);
}

.auth-brand {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  font-weight: 650;
  font-size: 17px;
  margin-bottom: 4px;
}

.auth-subtitle {
  text-align: center;
  color: var(--zp-text-muted);
  font-size: 13px;
  margin: 0 0 22px;
}

.mask-toggle {
  border: 0;
  background: transparent;
  padding: 0;
  cursor: pointer;
  color: var(--zp-text-muted);
}

.auth-error {
  margin-bottom: 16px;
}
</style>

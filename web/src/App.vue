<script setup lang="ts">
import { language, switchLanguage } from './i18n'
import { useRoute } from 'vue-router'
import { useAuthStore } from './stores/auth'
import AppShell from './components/AppShell.vue'
import Toast from 'primevue/toast'
import ConfirmDialog from 'primevue/confirmdialog'

const route = useRoute()
const auth = useAuthStore()
</script>

<template>
  <button v-if="route.meta.public || !auth.isAuthenticated" class="orbit-language" type="button" @click="switchLanguage"
    :aria-label="language === 'ru' ? 'Switch to English' : 'Переключить на русский'">
    <i class="pi pi-globe" /> {{ language === 'ru' ? 'English' : 'Русский' }}
  </button>
  <Toast position="top-right" />
  <ConfirmDialog />

  <template v-if="route.meta.public || !auth.isAuthenticated">
    <router-view />
  </template>
  <AppShell v-else>
    <router-view :key="['organization', 'network-detail'].includes(String(route.name)) ? route.path : undefined" />
  </AppShell>
</template>

<style scoped>
.orbit-language {
  position: fixed;
  right: 14px;
  top: 12px;
  z-index: 20;
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 7px 12px;
  background: var(--zp-surface);
  border: 1px solid var(--zp-language-border);
  border-radius: 20px;
  font: inherit;
  color: var(--zp-language);
  cursor: pointer;
}
.orbit-language:hover { background: var(--zp-language-bg); }
</style>

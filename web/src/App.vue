<script setup lang="ts">
import { useRoute } from 'vue-router'
import { useAuthStore } from './stores/auth'
import AppShell from './components/AppShell.vue'
import Toast from 'primevue/toast'
import ConfirmDialog from 'primevue/confirmdialog'

const route = useRoute()
const auth = useAuthStore()
</script>

<template>
  <Toast position="top-right" />
  <ConfirmDialog />

  <template v-if="route.meta.public">
    <router-view />
  </template>
  <AppShell v-else-if="auth.isAuthenticated">
    <router-view :key="['organization', 'network-detail'].includes(String(route.name)) ? route.path : undefined" />
  </AppShell>
</template>

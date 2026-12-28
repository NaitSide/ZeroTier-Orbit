<script setup lang="ts">
import { t } from '../i18n'
import { useAuthStore } from '../stores/auth'
import NetworksView from './NetworksView.vue'
import PasswordForm from '../components/PasswordForm.vue'

const auth = useAuthStore()
</script>

<template>
  <div v-if="auth.mustChangePassword" class="zp-page" style="max-width: 640px">
    <div class="zp-page-header">
      <div>
        <h1>{{ t('My account') }}</h1>
        <p class="zp-page-subtitle">{{ auth.username }}</p>
      </div>
    </div>

    <div class="zp-card">
      <p class="zp-card-title">{{ t('Change password') }}</p>
      <PasswordForm prefix="profile-" />
    </div>
  </div>
  <NetworksView v-else />
</template>

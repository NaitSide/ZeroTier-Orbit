import { createApp } from 'vue'
import { createPinia } from 'pinia'
import PrimeVue from 'primevue/config'
import ToastService from 'primevue/toastservice'
import ConfirmationService from 'primevue/confirmationservice'
import 'primeicons/primeicons.css'

import './style.css'
import App from './App.vue'
import router from './router'
import { api } from './api/client'
import { useAuthStore } from './stores/auth'
import { ztpanelTheme } from './theme'

const app = createApp(App)

app.use(createPinia())
// Discard the previous account's store even when the session is revoked
// while viewing a network. An incorrect current password is a form error.
api.interceptors.response.use(undefined, error => {
  const auth = useAuthStore()
  if (error.response?.status === 401 && auth.isAuthenticated &&
      error.response?.data?.error !== 'current password is incorrect') {
    auth.clearSession()
    void router.replace({ name: 'login', query: { redirect: router.currentRoute.value.fullPath } })
  }
  return Promise.reject(error)
})
app.use(router)
app.use(PrimeVue, {
  theme: {
    preset: ztpanelTheme,
    options: { darkModeSelector: '.zp-dark' },
  },
})
app.use(ToastService)
app.use(ConfirmationService)

app.mount('#app')

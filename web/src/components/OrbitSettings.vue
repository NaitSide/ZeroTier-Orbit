<script setup lang="ts">
import { computed, ref } from 'vue'
import ApiTokens from './ApiTokens.vue'
import UsersView from '../views/UsersView.vue'
import Dialog from 'primevue/dialog'
import { t, language, setLanguage } from '../i18n'
import { darkTheme, toggleTheme } from '../theme'
import { useAuthStore } from '../stores/auth'
import PasswordForm from './PasswordForm.vue'
import GatewaySettings from './GatewaySettings.vue'

const emit = defineEmits<{ close: [] }>()
const auth = useAuthStore()
const props = defineProps<{ initial?: string }>()
const active = ref(props.initial ?? 'Preferences')
const busy = ref(false)
const sections = computed(() => [
  { title: 'Preferences', icon: 'pi-sliders-h' },
  { title: 'My account', icon: 'pi-user' },
  ...(auth.owner ? [
    { title: 'Panel users', icon: 'pi-users' },
    { title: 'API and MCP', icon: 'pi-key' },
  ] : []),
  ...(auth.owner && auth.engines !== 'amneziawg' ? [{ title: 'Internet gateway', icon: 'pi-globe' }] : []),
  { title: 'About', icon: 'pi-info-circle' },
])

</script>

<template>
  <Dialog :visible="true" :header="t('Settings')" modal :close-button-props="{ 'aria-label': t('Close') }" :closable="!busy" :close-on-escape="!busy"
    :style="{ width: 'min(960px, 95vw)', maxHeight: '94dvh' }" :content-style="{ padding: 0, borderRadius: '0 0 10px 10px' }" @update:visible="emit('close')">
    <div class="settings">
      <nav :aria-label="t('Settings')">
        <button v-for="section in sections" :key="section.title" type="button" :disabled="busy"
          :aria-current="active === section.title ? 'page' : undefined" @click="active = section.title">
          <i class="pi" :class="section.icon" />{{ t(section.title) }}
        </button>
      </nav>
      <section>
        <h2>{{ t(active) }}</h2>
        <template v-if="active === 'Preferences'">
          <fieldset>
            <legend>{{ t('Appearance') }}</legend>
            <div class="options">
              <button :aria-pressed="!darkTheme" @click="darkTheme && toggleTheme()"><i class="pi pi-sun" />{{ t('Light theme') }}</button>
              <button :aria-pressed="darkTheme" @click="!darkTheme && toggleTheme()"><i class="pi pi-moon" />{{ t('Dark theme') }}</button>
            </div>
          </fieldset>
          <fieldset>
            <legend>{{ t('Language') }}</legend>
            <div class="options">
              <button :aria-pressed="language === 'ru'" @click="setLanguage('ru')">Русский</button>
              <button :aria-pressed="language === 'en'" @click="setLanguage('en')">English</button>
            </div>
          </fieldset>
          <p>{{ t('Your preferences are saved in this browser.') }}</p>
        </template>
        <template v-else-if="active === 'My account'">
          <p class="login">{{ t('Username') }} · {{ auth.username }}</p>
          <h3>{{ t('Change password') }}</h3>
          <PasswordForm prefix="profile-" />
        </template>
        <UsersView v-else-if="active === 'Panel users' && auth.owner" />
        <ApiTokens v-else-if="active === 'API and MCP' && auth.owner" />
        <GatewaySettings v-else-if="active === 'Internet gateway' && auth.owner" @busy="busy = $event" />
        <template v-else>
          <div class="brand">
            <img src="/favicon.svg" width="36" height="36" alt="" />
            <span>Orbit <small>v{{ auth.version }}</small></span>
          </div>
          <p>{{ t('Manage private networks and devices on your own server.') }}</p>
          <p><a href="https://github.com/NaitSide/zerotier-orbit" target="_blank" rel="noopener noreferrer">GitHub</a> · MIT</p>
          <p>{{ t('Based on') }} <a href="https://github.com/antonio-damaso/ztpanel" target="_blank" rel="noopener noreferrer">ZTPanel</a> · Antônio Vicente</p>
        </template>
      </section>
    </div>
  </Dialog>
</template>

<style scoped>
.settings { display: grid; grid-template-columns: 210px minmax(0,1fr); min-height: 386px; border-top: 1px solid var(--zp-border) }
nav { padding: 16px 10px; background: var(--zp-bg); border-right: 1px solid var(--zp-border) }
nav button, .options button { display: flex; align-items: center; gap: 10px; padding: 11px 12px; border: 1px solid transparent; color: var(--zp-text); border-radius: 8px; background: transparent; font: inherit; font-size: 13px; cursor: pointer }
nav button { width: 100%; margin-bottom: 4px; text-align: left; overflow-wrap: anywhere }
nav button:hover, .options button:hover { background: var(--zp-language-bg) }
nav button[aria-current] { background: var(--zp-surface); border-color: var(--zp-border); color: var(--zp-language); box-shadow: var(--zp-shadow); font-weight: 500 }
nav i, .options i { font-size: 14px }
section { padding: 24px 28px; min-width: 0; overflow-wrap: anywhere }
h2 { font-size: 18px; font-weight: 600; margin: 0 0 20px }
.login { margin: 0 }
h3 { font-size: 15px; margin: 20px 0 14px }
fieldset { padding: 0; border: none; margin: 0 0 24px; min-width: 0 }
legend { font-size: 14px; margin-bottom: 10px; padding: 0 }
.options { display: flex; gap: 10px; flex-wrap: wrap }
.options button { justify-content: center; border-color: var(--zp-border); min-width: 138px }
.options button[aria-pressed=true] { border-color: var(--zp-language); color: var(--zp-language); background: var(--zp-language-bg) }
p, small { color: var(--zp-text-muted); font-weight: 400; font-size: 13px; line-height: 1.65 }
.brand span { display: flex; align-items: baseline; gap: 10px }
.brand { display: flex; align-items: center; gap: 10px; font-weight: 600; font-size: 22px }
a { color: var(--zp-language) }
@media(max-width: 740px) {
  .settings { display: block }
  nav { display: grid; grid-template-columns: 1fr 1fr; border: none; padding: 8px }
  nav button { margin: 0; padding: 10px 6px; gap: 6px; font-size: 12px }
  section { padding: 20px 16px }
  .options button { min-width: 0; flex: 1; padding: 10px 6px; gap: 5px }
}
</style>

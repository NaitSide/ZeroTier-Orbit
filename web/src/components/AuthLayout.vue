<script setup lang="ts">
import { language, setLanguage, t } from '../i18n'
import { darkTheme, toggleTheme } from '../theme'

defineProps<{ subtitle: string }>()
defineEmits<{ submit: [] }>()
</script>

<template>
  <div class="auth-wrap">
    <form class="auth-card" @submit.prevent="$emit('submit')">
      <div class="auth-brand">
        <img src="/favicon.svg" width="32" height="32" alt="" />
        <span>Orbit</span>
      </div>
      <p class="auth-subtitle">{{ subtitle }}</p>
      <slot />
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
  max-width: var(--auth-card-width, 360px);
  background: var(--zp-surface);
  border: 1px solid var(--zp-border);
  border-radius: 12px;
  box-shadow: var(--zp-shadow);
  padding: 34px 30px;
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
</style>

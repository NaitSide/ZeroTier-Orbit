import { definePreset } from '@primeuix/themes'
import { ref } from 'vue'
import Aura from '@primeuix/themes/aura'

export const darkTheme = ref(document.documentElement.classList.contains('zp-dark'))

export function toggleTheme() {
  darkTheme.value = document.documentElement.classList.toggle('zp-dark')
  try {
    localStorage.setItem('orbit.theme', darkTheme.value ? 'dark' : 'light')
  } catch {
    // The theme still works for the current page.
  }
}

export const ztpanelTheme = definePreset(Aura, {
  semantic: {
    colorScheme: {
      dark: {
        surface: {
          0: '#ffffff', 50: '#f8fafc', 100: '#f1f5f9', 200: '#e2e8f0',
          300: '#cbd5e1', 400: '#a6b4c8', 500: '#8292a9', 600: '#50617a',
          700: '#314158', 800: '#223149', 900: '#162237', 950: '#101b2e',
        },
        primary: {
          color: '{primary.500}',
          hoverColor: '{primary.400}',
          activeColor: '{primary.600}',
          contrastColor: '#071a10',
        },
      },
    },
    primary: {
      50: '#eff6ff',
      100: '#dbeafe',
      200: '#bfdbfe',
      300: '#93c5fd',
      400: '#60a5fa',
      500: '#2563eb',
      600: '#1d4ed8',
      700: '#1e40af',
      800: '#1e3a8a',
      900: '#172554',
      950: '#0f172a',
    },
  },
})

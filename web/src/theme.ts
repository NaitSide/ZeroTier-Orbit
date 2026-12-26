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
  components: {
    button: {
      colorScheme: {
        dark: {
          root: {
            primary: {
              background: '{primary.700}',
              borderColor: '{primary.700}',
              hoverBackground: '{primary.800}',
              hoverBorderColor: '{primary.800}',
              activeBackground: '{primary.900}',
              activeBorderColor: '{primary.900}',
            },
          },
        },
      },
    },
  },
  semantic: {
    colorScheme: {
      dark: {
        surface: {
          0: '#e8eaed', 50: '#f8fafc', 100: '#e8eaed', 200: '#dfe2e7',
          300: '#c7ccd5', 400: '#a0a7b4', 500: '#818895', 600: '#4a505e',
          700: '#3a3f4b', 800: '#30343e', 900: '#23262e', 950: 'var(--zp-bg)',
        },
        formField: {
          background: '{surface.950}',
          borderColor: '{surface.600}',
        },
        primary: {
          color: '{primary.500}',
          hoverColor: '{primary.400}',
          activeColor: '{primary.600}',
          contrastColor: '#ffffff',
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

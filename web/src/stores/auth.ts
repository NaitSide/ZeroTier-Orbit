import { defineStore } from 'pinia'
import { useOrgsStore } from './orgs'
import { api, errorMessage } from '../api/client'

type Engines = 'zerotier' | 'amneziawg' | 'both'

interface MeResponse {
  engines: Engines
  mustChangePassword?: boolean
  version: string
  role: string
  username: string
}

interface LoginResponse extends MeResponse {
  mustChangePassword: boolean
}

export const useAuthStore = defineStore('auth', {
  state: () => ({
    owner: false,
    version: '',
    engines: 'zerotier' as Engines,
    username: null as string | null,
    mustChangePassword: false,
    // Whether we've checked for an existing session yet. Avoids a
    // flash of the login screen while that check is in flight.
    checked: false,
  }),
  getters: {
    isAuthenticated: (state) => state.username !== null,
  },
  actions: {
    async login(username: string, password: string) {
      try {
        const { data } = await api.post<LoginResponse>('/login', { username, password })
        if (this.username !== data.username) useOrgsStore().clear()
        this.username = data.username
        this.owner = data.role === 'owner'
        this.version = data.version
        this.engines = data.engines ?? 'zerotier'
        this.mustChangePassword = data.mustChangePassword
        return { ok: true as const }
      } catch (err) {
        const reason = errorMessage(err)
        const message = reason === 'invalid username or password' || reason === 'invalid credentials'
          ? 'Invalid username or password'
          : reason === 'invalid request body' ? 'Invalid request body' : 'Could not log in'
        return { ok: false as const, message }
      }
    },
    async logout() {
      try {
        await api.post('/logout')
      } finally {
        this.clearSession()
      }
    },
    clearSession() {
      useOrgsStore().clear()
      this.username = null
      this.owner = false
      this.mustChangePassword = false
      this.version = ''
      this.engines = 'zerotier'
    },
    async checkSession() {
      try {
        const { data } = await api.get<MeResponse>('/me')
        if (this.username !== data.username) useOrgsStore().clear()
        this.username = data.username
        this.owner = data.role === 'owner'
        this.version = data.version
        this.engines = data.engines ?? 'zerotier'
        this.mustChangePassword = !!data.mustChangePassword
      } catch {
        this.clearSession()
      } finally {
        this.checked = true
      }
    },
  },
})

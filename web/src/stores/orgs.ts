import { defineStore } from 'pinia'
import { api } from '../api/client'

export interface OrgMember {
  username: string
  role: 'ADMIN' | 'USER'
}

export interface Organization {
  id: string
  name: string
  createdAt: string
  members: OrgMember[]
  networkIds: string[]
}

export const useOrgsStore = defineStore('orgs', {
  state: () => ({
    organizations: [] as Organization[],
    loaded: false,
    generation: 0,
  }),
  actions: {
    clear() {
      this.generation++
      this.organizations = []
      this.loaded = false
    },
    async load(force = false) {
      if (this.loaded && !force) return
      const generation = ++this.generation
      const { data } = await api.get<Organization[]>('/organizations')
      if (generation !== this.generation) return
      this.organizations = data
      this.loaded = true
    },
    async create(name: string) {
      const generation = this.generation
      const { data } = await api.post<Organization>('/organizations', { name })
      if (generation === this.generation) this.organizations.push(data)
      return data
    },
  },
})

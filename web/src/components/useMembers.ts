import { computed, onMounted, onUnmounted, ref } from 'vue'
import { isAxiosError } from 'axios'
import { api } from '../api/client'
import { language } from '../i18n'
import type { Peer } from './peerStatus'

export interface Member {
  recentHandshake?: boolean
  handshake?: number
  address: string
  name: string
  authorized: boolean
  activeBridge: boolean
  ipAssignments?: string[]
  peer?: Peer | null
  peerUnavailable?: boolean
}

const interval = 30_000
const maxAge = 2 * interval

// One snapshot per network detail view. Both tabs use the same request and clock.
export function useMembers(networkId: string) {
  const members = ref<Member[]>([])
  const udp = ref<{port: string; rx: string; tx: string}>()
  const loading = ref(false)
  const loaded = ref(false)
  const failed = ref(false)
  const denied = ref(false)
  const stale = ref(false)
  const lastGood = ref(0)
  const lastUpdate = computed(() => lastGood.value
    ? new Date(lastGood.value).toLocaleTimeString(language.value === 'ru' ? 'ru-RU' : 'en-GB')
    : '')
  let request: AbortController | undefined
  let timer: number
  let expiry: number
  let disposed = false
  let started = false

  function invalidate() {
    request?.abort()
    request = undefined
    loading.value = false
  }

  async function reload() {
    if (disposed) return
    started = true
    invalidate()
    const current = new AbortController()
    request = current
    loading.value = true
    try {
      const { data, headers } = await api.get<Member[]>('/networks/' + networkId + '/members', {
        signal: current.signal, timeout: 25_000,
      })
      if (current.signal.aborted) return
      if (!Array.isArray(data)) throw new Error('Invalid member list')
      const unavailable = data.some(member => member.peerUnavailable)
      const port = headers['x-orbit-udp-port']
      udp.value = port ? { port, rx: headers['x-orbit-udp-rx'], tx: headers['x-orbit-udp-tx'] } : undefined
      members.value = data
      loaded.value = true
      failed.value = false
      denied.value = false
      stale.value = unavailable
      if (!stale.value) {
        lastGood.value = Date.now()
        window.clearTimeout(expiry)
        expiry = window.setTimeout(() => { stale.value = true }, maxAge)
      }
    } catch (err) {
      if (current.signal.aborted) return
      const code = isAxiosError(err) ? err.response?.status : undefined
      if (code === 401 || code === 403 || code === 404) {
        started = false
        denied.value = true
        members.value = []
        loaded.value = false
        lastGood.value = 0
      }
      failed.value = true
      stale.value = true
    } finally {
      if (request === current) {
        request = undefined
        loading.value = false
      }
    }
  }

  function poll() {
    if (lastGood.value && Date.now() - lastGood.value >= maxAge) stale.value = true
    if (started && !document.hidden && !loading.value) void reload()
  }

  onMounted(() => {
    timer = window.setInterval(poll, interval)
    document.addEventListener('visibilitychange', poll)
  })
  onUnmounted(() => {
    disposed = true
    invalidate()
    window.clearInterval(timer)
    window.clearTimeout(expiry)
    document.removeEventListener('visibilitychange', poll)
  })

  return { members, udp, loading, loaded, failed, denied, stale, lastUpdate, reload }
}

export type MemberList = ReturnType<typeof useMembers>

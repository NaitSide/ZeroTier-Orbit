export interface Peer {
  latency?: number
  versionMajor?: number
  tunneled?: boolean
  paths?: { active?: boolean; expired?: boolean; preferred?: boolean }[]
}

export function peerStatus(peer?: Peer | null, controller = false, stale = false) {
  if (controller) return 'controller'
  if (stale) return 'unknown'
  if (!peer) return 'offline'

  // Prefer explicit ZeroTier path information to latency and version heuristics.
  if (peer.paths !== undefined) {
    if (!Array.isArray(peer.paths) || peer.paths.some(p => !p || typeof p !== 'object')) return 'unknown'
    if (peer.paths.length === 0) return 'relay'
    const usable = peer.paths.filter(p => p.expired !== true && p.active !== false)
    if (!usable.length) return 'unknown'
    if (peer.tunneled || usable.every(p => p.preferred === false)) return 'relay'
    if (usable.some(p => p.active || p.preferred || p.expired === false)) return 'online'
    return 'unknown'
  }
  // Older responses may have no path information.
  if (peer.tunneled || peer.latency === -1) return 'relay'
  if (peer.versionMajor !== -1 && typeof peer.latency === 'number' && peer.latency >= 0) return 'online'
  return 'unknown'
}

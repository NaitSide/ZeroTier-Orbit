export interface Peer {
  latency?: number
  versionMajor?: number
  version?: string
}

export function peerStatus(peer?: Peer | null, controller = false) {
  if (controller) return 'controller'
  if (!peer || peer.versionMajor === -1) return 'offline'
  if (peer.latency === -1) return 'relay'
  return 'online'
}

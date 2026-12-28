function dotted(n: number) {
  return [24, 16, 8, 0].map(bits => (n >>> bits) & 255).join('.')
}

export const masks = Array.from({ length: 15 }, (_, i) => {
  const bits = i + 16
  return { bits, label: dotted(2 ** 32 - 2 ** (32 - bits)) + ' (/' + bits + ')' }
})

function ipv4(address: string) {
  const parts = address?.trim().split('.')
  if (parts?.length !== 4 || parts.some(x => !/^(0|[1-9][0-9]{0,2})$/.test(x) || +x > 255)) return
  return parts.reduce((sum, octet) => sum * 256 + Number(octet), 0)
}

export interface NetworkRoute {
  target: string
  via?: string | null
}

// Match direct routes in the controller inventory, including old 0.0.0.0 next hops.
export function directSubnets(routes?: NetworkRoute[] | null) {
  const subnets = new Set<string>()
  for (const route of routes ?? []) {
    if (!route || (route.via && route.via !== '0.0.0.0')) continue
    const match = /^(\d+\.\d+\.\d+\.\d+)\/([1-9]|[12]\d|3[0-2])$/.exec(route.target)
    if (!match) continue
    const ip = ipv4(match[1]!)
    if (ip === undefined) continue
    const size = 2 ** (32 - Number(match[2]))
    subnets.add(dotted(ip - ip % size) + '/' + match[2])
  }
  return [...subnets]
}

export function subnetPlan(address: string, prefix: number) {
  const ip = ipv4(address)
  if (ip === undefined) return
  const a = ip >>> 24
  const b = (ip >>> 16) & 255
  if (!(a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168))) return
  const size = 2 ** (32 - prefix)
  const base = ip - ip % size
  return {
    target: dotted(base) + '/' + prefix,
    gateway: dotted(base + 1),
    pool: { ipRangeStart: dotted(base + 2), ipRangeEnd: dotted(base + size - 2) },
    count: size - 3,
  }
}

// AmneziaWG assigns the first host to a device too. Only network and broadcast are reserved.
export function freeDeviceAddresses(subnet: string, assigned: Set<string>) {
  const [address = '', mask] = subnet.split('/')
  const base = ipv4(address)
  const bits = Number(mask)
  if (base === undefined || !Number.isInteger(bits) || bits < 16 || bits > 30) return []
  const size = 2 ** (32 - bits)
  if (base % size !== 0) return []
  const broadcast = base + size - 1
  const free: string[] = []
  for (let ip = base + 1; ip < broadcast; ip++) {
    const value = dotted(ip)
    if (!assigned.has(value)) free.push(value)
  }
  return free
}

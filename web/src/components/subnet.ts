function dotted(n: number) {
  return [24, 16, 8, 0].map(bits => (n >>> bits) & 255).join('.')
}

export const masks = Array.from({ length: 15 }, (_, i) => {
  const bits = i + 16
  return { bits, label: dotted(2 ** 32 - 2 ** (32 - bits)) + ' (/' + bits + ')' }
})

export function subnetPlan(address: string, prefix: number) {
  const parts = address?.trim().split('.')
  if (parts?.length !== 4 || parts.some(x => !/^(0|[1-9][0-9]{0,2})$/.test(x) || +x > 255)) return
  const [a, b] = parts.map(Number)
  if (!(a === 10 || (a === 172 && b! >= 16 && b! <= 31) || (a === 192 && b === 168))) return
  const size = 2 ** (32 - prefix)
  const ip = parts.reduce((sum, octet) => sum * 256 + Number(octet), 0)
  const base = ip - ip % size
  return {
    target: dotted(base) + '/' + prefix,
    gateway: dotted(base + 1),
    pool: { ipRangeStart: dotted(base + 2), ipRangeEnd: dotted(base + size - 2) },
    count: size - 3,
  }
}

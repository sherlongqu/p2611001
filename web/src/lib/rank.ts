const ALPHABET = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz'
const WIDTH = 12
const BASE = 62n

function decode(s: string) {
  let n = 0n
  for (const c of s) {
    const idx = ALPHABET.indexOf(c)
    if (idx < 0) throw new Error('invalid rank')
    n = n * BASE + BigInt(idx)
  }
  return n
}

function encode(n: bigint) {
  if (n < 0n) n = 0n
  let out = ''
  while (n > 0n) {
    out = ALPHABET[Number(n % BASE)] + out
    n = n / BASE
  }
  return out.padStart(WIDTH, '0').slice(-WIDTH)
}

export function rankBetween(a?: string | null, b?: string | null) {
  let lo = a ? decode(a) : 0n
  let hi = b ? decode(b) : BASE ** BigInt(WIDTH)
  if (hi <= lo) throw new Error('sort conflict')
  const mid = lo + (hi - lo) / 2n
  if (mid <= lo || mid >= hi) throw new Error('sort conflict')
  return encode(mid)
}

export function rankAfter(last?: string | null) {
  const n = last ? decode(last) : 0n
  return encode(n + 1024n)
}

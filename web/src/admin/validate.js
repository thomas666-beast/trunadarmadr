export function normalizeFingerprint(s) {
  const v = String(s ?? '').replace(/[\s:-]/g, '').toUpperCase()
  return /^[0-9A-F]{32}$/.test(v) ? v : null
}

export function formatFingerprint(fp) {
  return String(fp ?? '').replace(/(.{4})(?=.)/g, '$1 ').trim()
}

export function isValidHost(s) {
  const v = String(s ?? '').trim()
  if (!/^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:\d{1,5})?$/i.test(v)) return false
  const port = v.split(':')[1]
  return port === undefined || (Number(port) >= 1 && Number(port) <= 65535)
}

// 'empty' | 'invalid' | 'match' | 'mismatch'
export function fingerprintCheck(pasted, actual) {
  if (!String(pasted ?? '').trim()) return 'empty'
  const a = normalizeFingerprint(pasted)
  if (!a) return 'invalid'
  return a === normalizeFingerprint(actual) ? 'match' : 'mismatch'
}

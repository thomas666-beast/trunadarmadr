const RE = /^[a-z0-9][a-z0-9._+-]{0,63}@[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:\d{1,5})?$/i

export function isValidAddress(s) {
  const v = String(s ?? '').trim()
  if (!RE.test(v)) return false
  const port = v.split('@')[1].split(':')[1]
  return port === undefined || (Number(port) >= 1 && Number(port) <= 65535)
}


export function initials(addr) {
  const local = String(addr ?? '').split('@')[0]
  const parts = local.split(/[._+-]+/).filter(Boolean)
  const a = parts[0]?.[0] ?? '?'
  const b = parts.length > 1 ? parts[1][0] : ''
  return (a + b).toUpperCase()
}

export function hue(addr) {
  let h = 0
  for (const c of String(addr ?? '').toLowerCase()) h = (h * 31 + c.charCodeAt(0)) % 360
  return h
}

export function hostOf(addr) {
  return String(addr ?? '').split('@')[1] ?? ''
}

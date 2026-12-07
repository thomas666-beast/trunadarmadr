const RE = /^[a-z0-9][a-z0-9._+-]{0,63}@[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:\d{1,5})?$/i

export function isValidAddress(s) {
  const v = String(s ?? '').trim()
  if (!RE.test(v)) return false
  const port = v.split('@')[1].split(':')[1]
  return port === undefined || (Number(port) >= 1 && Number(port) <= 65535)
}

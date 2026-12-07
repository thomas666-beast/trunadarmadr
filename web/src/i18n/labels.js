import { i18n, FALLBACK } from './index'

// Translate a server-provided identifier (folder, status…) if a key exists, else show it raw.
export function labelFor(prefix, value) {
  const { t, te } = i18n.global
  const key = `${prefix}.${value}`
  return te(key, FALLBACK) ? t(key) : String(value)
}

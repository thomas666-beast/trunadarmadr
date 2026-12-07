import { createI18n } from 'vue-i18n'
import en from './locales/en.json'

export const FALLBACK = 'en'
const KEY = 'truna.locale'
const RTL = new Set(['ar', 'he', 'fa', 'ur'])

// Every other file in ./locales is picked up automatically and loaded on demand.
const loaders = import.meta.glob(['./locales/*.json', '!./locales/en.json'])
export const available = [FALLBACK, ...Object.keys(loaders).map((p) => p.match(/\/([^/]+)\.json$/)[1])].sort()
const loaded = new Set([FALLBACK])

export const i18n = createI18n({
  legacy: false,
  locale: FALLBACK,
  fallbackLocale: FALLBACK,
  messages: { en },
})

export async function setLocale(code) {
  if (!available.includes(code)) code = FALLBACK
  if (!loaded.has(code)) {
    const mod = await loaders[`./locales/${code}.json`]()
    i18n.global.setLocaleMessage(code, mod.default)
    loaded.add(code)
  }
  i18n.global.locale.value = code
  document.documentElement.lang = code
  document.documentElement.dir = RTL.has(code.split('-')[0]) ? 'rtl' : 'ltr'
  try { localStorage.setItem(KEY, code) } catch { /* private mode */ }
}

export function initialLocale() {
  let saved = null
  try { saved = localStorage.getItem(KEY) } catch { /* private mode */ }
  if (saved && available.includes(saved)) return saved
  for (const lang of navigator.languages ?? []) {
    const base = lang.split('-')[0].toLowerCase()
    const hit = available.find((a) => a.toLowerCase() === lang.toLowerCase())
      ?? available.find((a) => a.split('-')[0].toLowerCase() === base)
    if (hit) return hit
  }
  return FALLBACK
}

export function languageName(code) {
  try { return new Intl.DisplayNames([code], { type: 'language' }).of(code) } catch { return code }
}

export function formatDate(iso, opts) {
  return new Intl.DateTimeFormat(i18n.global.locale.value, opts).format(new Date(iso))
}

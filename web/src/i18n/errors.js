import { i18n, FALLBACK } from './index'

// Order: server error code -> HTTP status -> server message -> generic text.
export function errorText(e) {
  const { t, te } = i18n.global
  if (e?.code && te(`errors.${e.code}`, FALLBACK)) return t(`errors.${e.code}`)
  if (e?.status === 0) return t('errors.network')
  if ([401, 403, 404, 429].includes(e?.status)) return t(`errors.status_${e.status}`)
  if (e?.status >= 500) return t('errors.status_5xx')
  return e?.message || t('errors.generic')
}

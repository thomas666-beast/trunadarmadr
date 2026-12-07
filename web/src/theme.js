const KEY = 'trun-theme'

function stored() {
  try {
    const v = localStorage.getItem(KEY)
    return v === 'dark' || v === 'light' ? v : null
  } catch {
    return null
  }
}

export function currentTheme() {
  return document.documentElement.dataset.theme || 'light'
}

export function applyTheme(t) {
  document.documentElement.dataset.theme = t
}

export function initTheme() {
  const mq = window.matchMedia?.('(prefers-color-scheme: dark)')
  applyTheme(stored() ?? (mq?.matches ? 'dark' : 'light'))
  mq?.addEventListener?.('change', (e) => {
    if (!stored()) applyTheme(e.matches ? 'dark' : 'light')
  })
}

export function toggleTheme() {
  const next = currentTheme() === 'dark' ? 'light' : 'dark'
  applyTheme(next)
  try {
    localStorage.setItem(KEY, next)
  } catch {
    // storage unavailable: the choice lasts for this page only
  }
  return next
}

if (typeof document !== 'undefined') initTheme()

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
  return document.documentElement.dataset.theme || 'dark'
}

export function applyTheme(t) {
  document.documentElement.dataset.theme = t
}

// The geek theme is dark unless the user picked light.
export function initTheme() {
  applyTheme(stored() ?? 'dark')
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

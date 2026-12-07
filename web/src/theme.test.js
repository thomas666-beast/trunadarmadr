import { beforeEach, describe, expect, it } from 'vitest'
import { applyTheme, currentTheme, toggleTheme } from './theme'

beforeEach(() => {
  localStorage.clear()
  applyTheme('light')
})

describe('theme', () => {
  it('toggles and remembers the choice', () => {
    expect(toggleTheme()).toBe('dark')
    expect(currentTheme()).toBe('dark')
    expect(localStorage.getItem('trun-theme')).toBe('dark')
    expect(toggleTheme()).toBe('light')
    expect(document.documentElement.dataset.theme).toBe('light')
  })
})

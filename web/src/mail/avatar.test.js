import { describe, expect, it } from 'vitest'
import { hostOf, hue, initials } from './address'

describe('avatar helpers', () => {
  it('builds initials from the local part', () => {
    expect(initials('alice@acme.example')).toBe('A')
    expect(initials('jane.doe@globex.example:9443')).toBe('JD')
    expect(initials('')).toBe('?')
  })
  it('gives a stable hue in range', () => {
    expect(hue('bob@x')).toBe(hue('BOB@x'))
    expect(hue('bob@x')).toBeGreaterThanOrEqual(0)
    expect(hue('bob@x')).toBeLessThan(360)
  })
  it('extracts the host', () => {
    expect(hostOf('bob@globex.example:9443')).toBe('globex.example:9443')
    expect(hostOf('nobody')).toBe('')
  })
})

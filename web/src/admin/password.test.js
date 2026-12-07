import { describe, expect, it } from 'vitest'
import { generatePassword } from './password'

describe('generatePassword', () => {
  it('makes 24 characters from the safe alphabet', () => {
    const p = generatePassword()
    expect(p).toHaveLength(24)
    expect(p).toMatch(/^[A-HJ-NP-Za-km-z2-9]+$/)
  })
  it('honours the length and does not repeat', () => {
    expect(generatePassword(40)).toHaveLength(40)
    expect(new Set(Array.from({ length: 20 }, () => generatePassword())).size).toBe(20)
  })
})

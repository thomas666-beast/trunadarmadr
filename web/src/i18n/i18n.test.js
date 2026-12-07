import { describe, expect, it } from 'vitest'
import { ApiError } from '../api'
import { errorText } from './errors'
import { labelFor } from './labels'
import { available, i18n } from './index'

const files = import.meta.glob('./locales/*.json', { eager: true, import: 'default' })
const flat = (o, p = '') =>
  Object.entries(o).flatMap(([k, v]) => (v && typeof v === 'object' ? flat(v, p + k + '.') : [[p + k, v]]))
const placeholders = (s) => [...String(s).matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort().join(',')
const en = Object.fromEntries(flat(files['./locales/en.json']))

describe('locale files', () => {
  it('English has no empty strings', () => {
    for (const [k, v] of Object.entries(en)) expect(v, k).not.toBe('')
  })

  for (const [path, data] of Object.entries(files)) {
    if (path.endsWith('/en.json')) continue
    it(`${path} has only known keys and the same placeholders`, () => {
      for (const [k, v] of flat(data)) {
        expect(en, `unknown key ${k}`).toHaveProperty(k)
        expect(placeholders(v), `placeholders of ${k}`).toBe(placeholders(en[k]))
      }
    })
  }

  it('lists English as available', () => {
    expect(available).toContain('en')
  })
})

describe('errorText', () => {
  it('maps network, status and code', () => {
    expect(errorText(new ApiError(0, 'x', 'network'))).toBe('Cannot reach the server. Check your connection.')
    expect(errorText(new ApiError(429, 'raw'))).toBe('Too many requests. Try again later.')
    expect(errorText(new ApiError(503, 'raw'))).toBe('The server had a problem. Try again later.')
  })
  it('passes through server messages for other statuses and falls back otherwise', () => {
    expect(errorText(new ApiError(409, 'user already exists'))).toBe('user already exists')
    expect(errorText({})).toBe('Something went wrong.')
  })
})

describe('labelFor', () => {
  it('translates known identifiers and shows unknown ones raw', () => {
    expect(labelFor('folders', 'inbox')).toBe('Inbox')
    expect(labelFor('folders', 'archive-2027')).toBe('archive-2027')
  })
  it('plural messages work', () => {
    const t = i18n.global.t
    expect(t('delivery.attempts', { n: 1 }, 1)).toBe('1 attempt')
    expect(t('delivery.attempts', { n: 3 }, 3)).toBe('3 attempts')
  })
})

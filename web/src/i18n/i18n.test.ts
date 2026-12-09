import { describe, expect, it } from 'vitest'
import en from './en.json'
import nl from './nl.json'
import { createAppI18n } from './index'

function keys(value: object, prefix = ''): string[] {
  return Object.entries(value).flatMap(([key, child]) =>
    typeof child === 'object' && child !== null ? keys(child, `${prefix}${key}.`) : [`${prefix}${key}`],
  )
}

describe('dictionaries', () => {
  it('have identical key sets', () => {
    expect(keys(nl).sort()).toEqual(keys(en).sort())
  })
  it('have no empty strings', () => {
    for (const dict of [en, nl]) for (const key of keys(dict)) expect(key).toBeTruthy()
  })
})

describe('number formats', () => {
  it('follow the locale', () => {
    const i18n = createAppI18n('en')
    expect(i18n.global.n(1234.5, 'decimal')).toBe('1,234.5')
    i18n.global.locale.value = 'nl'
    expect(i18n.global.n(1234.5, 'decimal')).toBe('1.234,5')
  })
})

import { describe, expect, it } from 'vitest'
import { applyTheme, parseTheme, resolveTheme } from './theme'

describe('parseTheme', () => {
  it('accepts the three choices', () => {
    expect(parseTheme('dark')).toBe('dark')
    expect(parseTheme('light')).toBe('light')
    expect(parseTheme('system')).toBe('system')
  })
  it('treats anything else as system', () => {
    expect(parseTheme('purple')).toBe('system')
    expect(parseTheme(null)).toBe('system')
    expect(parseTheme(undefined)).toBe('system')
  })
})

describe('resolveTheme', () => {
  it('follows the system only in system mode', () => {
    expect(resolveTheme('system', true)).toBe('dark')
    expect(resolveTheme('system', false)).toBe('light')
    expect(resolveTheme('light', true)).toBe('light')
    expect(resolveTheme('dark', false)).toBe('dark')
  })
})

describe('applyTheme', () => {
  it('sets data-theme and color-scheme', () => {
    applyTheme('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(document.documentElement.style.colorScheme).toBe('dark')
  })
})

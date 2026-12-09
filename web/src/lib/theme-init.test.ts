import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, describe, expect, it, vi } from 'vitest'

const source = readFileSync(resolve(process.cwd(), 'public/theme-init.js'), 'utf8')

function runInit(stored: string | null, prefersDark: boolean) {
  localStorage.clear()
  if (stored !== null) localStorage.setItem('timekeepr.theme', stored)
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: prefersDark && query.includes('dark') }))
  document.documentElement.removeAttribute('data-theme')
  document.documentElement.style.colorScheme = ''
  new Function(source)()
  return { theme: document.documentElement.getAttribute('data-theme'), scheme: document.documentElement.style.colorScheme }
}

afterEach(() => vi.unstubAllGlobals())

describe('theme-init.js', () => {
  it('uses a stored dark or light choice regardless of the system', () => {
    expect(runInit('dark', false)).toEqual({ theme: 'dark', scheme: 'dark' })
    expect(runInit('light', true)).toEqual({ theme: 'light', scheme: 'light' })
  })
  it('follows the system for system, missing and invalid values', () => {
    expect(runInit('system', true).theme).toBe('dark')
    expect(runInit(null, false).theme).toBe('light')
    expect(runInit('purple', true).theme).toBe('dark')
  })
})

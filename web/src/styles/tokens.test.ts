import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const css = readFileSync(resolve(process.cwd(), 'src/styles/tokens.css'), 'utf8')

function block(selector: RegExp): Record<string, string> {
  const match = css.match(new RegExp(`${selector.source}\\s*\\{([^}]*)\\}`))
  if (!match) throw new Error(`no block for ${selector}`)
  const tokens: Record<string, string> = {}
  for (const [, name, value] of (match[1] ?? '').matchAll(/--color-([a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\s*;/g)) {
    tokens[name as string] = value as string
  }
  return tokens
}

const themes = {
  light: block(/:root,\s*:root\[data-theme='light'\]/),
  dark: block(/:root\[data-theme='dark'\]/),
}

function luminance(hex: string): number {
  const channel = (offset: number) => {
    const c = parseInt(hex.slice(offset, offset + 2), 16) / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5)
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number]
  return (hi + 0.05) / (lo + 0.05)
}

const required = [
  'bg', 'surface', 'surface-raised', 'border', 'text', 'text-muted', 'accent', 'accent-contrast', 'focus',
  'success', 'warning', 'danger', 'info', 'border-subtle', 'shell', 'shell-text', 'shell-hover', 'shell-active', 'shell-border', 'chart-1', 'chart-2', 'chart-3', 'chart-4', 'chart-5', 'chart-6',
]

describe.each(Object.entries(themes))('%s theme', (_name, tokens) => {
  it('defines every required token', () => {
    for (const name of required) expect(tokens[name], name).toBeTruthy()
  })

  it('has readable text on every ground (4.5:1)', () => {
    for (const ground of ['bg', 'surface', 'surface-raised']) {
      for (const text of ['text', 'text-muted']) {
        expect(contrast(tokens[text]!, tokens[ground]!), `${text} on ${ground}`).toBeGreaterThanOrEqual(4.5)
      }
    }
    expect(contrast(tokens['accent-contrast']!, tokens['accent']!), 'accent-contrast on accent').toBeGreaterThanOrEqual(4.5)
  })

  it('has a visible focus indicator and control borders (3:1)', () => {
    for (const ground of ['bg', 'surface']) {
      expect(contrast(tokens['focus']!, tokens[ground]!), `focus on ${ground}`).toBeGreaterThanOrEqual(3)
      expect(contrast(tokens['border']!, tokens[ground]!), `border on ${ground}`).toBeGreaterThanOrEqual(3)
    }
  })

  it('keeps accent links and status colors readable on the grounds (4.5:1)', () => {
    for (const name of ['accent', 'success', 'warning', 'danger', 'info']) {
      for (const ground of ['bg', 'surface', 'surface-raised']) {
        expect(contrast(tokens[name]!, tokens[ground]!), `${name} on ${ground}`).toBeGreaterThanOrEqual(4.5)
      }
    }
  })

  it('keeps the header readable and focusable (4.5:1 text, 3:1 focus)', () => {
    for (const ground of ['shell', 'shell-hover', 'shell-active']) {
      expect(contrast(tokens['shell-text']!, tokens[ground]!), `shell-text on ${ground}`).toBeGreaterThanOrEqual(4.5)
    }
    expect(contrast(tokens['shell-text']!, tokens['shell']!), 'focus ring on shell').toBeGreaterThanOrEqual(3)
  })
})

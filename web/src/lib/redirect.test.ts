import { describe, expect, it } from 'vitest'
import { safeRedirect } from './redirect'

describe('safeRedirect', () => {
  it.each(['/', '/o/example', '/o/example?tab=1#x', '/o/sample/entries'])('keeps %s', (value) => {
    expect(safeRedirect(value)).toBe(value)
  })

  it.each([
    undefined,
    null,
    42,
    ['/o/example'],
    '',
    'o/example',
    'https://evil.example.com/',
    '//evil.example.com',
    '/\\evil.example.com',
    '/login',
    '/login?redirect=/',
    '/login/x',
    '/\t/evil.example.com',
    '/o/x\nSet-Cookie: a=b',
  ])('turns %j into /', (value) => {
    expect(safeRedirect(value)).toBe('/')
  })
})

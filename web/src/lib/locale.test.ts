import { describe, expect, it } from 'vitest'
import { detectLocale } from './locale'

describe('detectLocale', () => {
  it('uses the first supported browser language', () => {
    expect(detectLocale(null, ['nl-NL', 'en-US'])).toBe('nl')
    expect(detectLocale(null, ['de-DE', 'en-GB'])).toBe('en')
    expect(detectLocale(null, ['de-DE'])).toBe('en')
    expect(detectLocale(null, [])).toBe('en')
  })
  it('prefers a valid stored value', () => {
    expect(detectLocale('en', ['nl-NL'])).toBe('en')
    expect(detectLocale('nl', ['en-US'])).toBe('nl')
  })
  it('ignores an invalid stored value', () => {
    expect(detectLocale('fr', ['nl'])).toBe('nl')
  })
})

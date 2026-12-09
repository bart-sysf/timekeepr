import { describe, expect, it } from 'vitest'
import { formatKilometers, parseKilometers } from './distance'

describe('parseKilometers', () => {
  it.each([
    ['12,5', 12500],
    ['12.345', 12345],
    ['0,001', 1],
    [' 7 ', 7000],
    ['2000', 2_000_000],
    ['0.5', 500],
    ['00012', 12000],
  ])('accepts %j as %i meters', (input, meters) => {
    expect(parseKilometers(input)).toEqual({ ok: true, meters })
  })

  it.each([
    ['0,0005', 'precision'],
    ['1,2345', 'precision'],
    ['12.3450', 'precision'],
    ['0', 'range'],
    ['0,000', 'range'],
    ['2000,001', 'range'],
    ['99999999999999999999', 'range'],
    ['1.234,5', 'invalid'],
    ['.5', 'invalid'],
    ['5.', 'invalid'],
    ['', 'invalid'],
    ['   ', 'invalid'],
    ['-1', 'invalid'],
    ['1e3', 'invalid'],
    ['1,2,3', 'invalid'],
    ['abc', 'invalid'],
  ])('refuses %j as %s', (input, reason) => {
    expect(parseKilometers(input)).toEqual({ ok: false, reason })
  })
})

describe('formatKilometers', () => {
  it('follows the locale and drops needless zeros', () => {
    expect(formatKilometers(12500, 'en')).toBe('12.5')
    expect(formatKilometers(12500, 'nl')).toBe('12,5')
    expect(formatKilometers(32500, 'en')).toBe('32.5')
    expect(formatKilometers(1, 'en')).toBe('0.001')
    expect(formatKilometers(2000, 'en')).toBe('2')
    expect(formatKilometers(1_234_567, 'en')).toBe('1,234.567')
  })
})

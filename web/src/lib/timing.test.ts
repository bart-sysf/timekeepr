import { describe, expect, it } from 'vitest'
import { resolveWall, startEndMinutes } from './timing'

const zone = 'Europe/Amsterdam'

// The rows of TestMinutes in internal/timing/timing_test.go.
describe('startEndMinutes', () => {
  it.each<[string, string, string, boolean, number | string]>([
    ['2027-01-15', '09:00', '11:30', false, 150],
    ['2027-01-15', '22:00', '06:00', true, 480],
    ['2027-01-15', '00:00', '00:00', true, 1440],
    ['2027-01-15', '11:30', '09:00', false, 'not_after_start'],
    ['2027-01-15', '09:00', '09:00', false, 'not_after_start'],
    ['2027-03-28', '02:30', '04:00', false, 'start_nonexistent'],
    ['2027-03-28', '01:00', '02:15', false, 'end_nonexistent'],
    ['2027-03-28', '01:30', '03:30', false, 60],
    ['2027-03-27', '22:00', '06:00', true, 420],
    ['2027-10-31', '01:30', '03:30', false, 180],
    ['2027-10-31', '02:30', '03:00', false, 90],
    ['2027-10-31', '02:00', '02:59', false, 59],
    ['2027-10-30', '22:00', '06:00', true, 540],
    ['2027-10-31', '00:00', '00:00', true, 'range'],
    ['2027-01-15', '08:00', '09:00', true, 'range'],
  ])('%s %s-%s next=%s', (date, start, end, nextDay, want) => {
    const expected = typeof want === 'number' ? { ok: true, minutes: want } : { ok: false, reason: want }
    expect(startEndMinutes(date, start, end, nextDay, zone)).toEqual(expected)
  })
})

describe('resolveWall', () => {
  it('takes the first occurrence of a repeated time', () => {
    expect(new Date(resolveWall('2027-10-31', 2, 30, zone) as number).toISOString()).toBe('2027-10-31T00:30:00.000Z')
  })
  it('knows a skipped time', () => {
    expect(resolveWall('2027-03-28', 2, 30, zone)).toBeNull()
  })
})

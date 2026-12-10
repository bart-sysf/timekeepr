import { describe, expect, it } from 'vitest'
import { formatDuration, parseDuration } from './duration'

describe('parseDuration', () => {
  it.each<[string, number]>([
    ['2,5', 150],
    ['2.5', 150],
    ['2', 120],
    ['0,25', 15],
    ['0.75', 45],
    ['1,1', 66],
    ['1,33', 80],
    ['0,01', 1],
    ['2:30', 150],
    ['2h 30m', 150],
    ['2h30', 150],
    ['2H', 120],
    ['1,5h', 90],
    ['45m', 45],
    ['45 min', 45],
    [' 3 ', 180],
    ['24', 1440],
    ['1.5h', 90],
    ['30m', 30],
    ['2h75', 195],
    ['2h 75m', 195],
    ['1,5h 30m', 120],
    ['0h 90', 90],
    ['2h 59m', 179],
  ])('reads %j as %i minutes', (input, minutes) => {
    expect(parseDuration(input)).toEqual({ ok: true, minutes })
  })

  it.each(['0,005', '2:75', '', '-1', '2,5,0', '1.000', '2h 3,5m'])('refuses %j as invalid', (input) => {
    expect(parseDuration(input)).toEqual({ ok: false, reason: 'invalid' })
  })

  it.each(['24,5', '0', '0:00', '23h 61m'])('refuses %j as out of range', (input) => {
    expect(parseDuration(input)).toEqual({ ok: false, reason: 'range' })
  })
})

describe('formatDuration', () => {
  it.each<[number, string]>([
    [150, '2:30'],
    [5, '0:05'],
    [1440, '24:00'],
    [12630, '210:30'],
    [0, '0:00'],
  ])('writes %i as %s', (minutes, text) => {
    expect(formatDuration(minutes)).toBe(text)
  })
})

import { describe, expect, it } from 'vitest'
import type { Route } from './catalog'
import { kilometersText } from './distance'
import { applyReturnTrip, emptyForm, patchBody, slotFor } from './entryForm'

describe('timing in a PATCH', () => {
  const clock = emptyForm({ timing: 'startEnd', start: '09:00', end: '11:30', duration: '2:30' })
  const duration = emptyForm({ timing: 'duration', duration: '2:30' })

  it('sends only the duration when switching from start and end', () => {
    expect(patchBody('time', clock, { ...clock, timing: 'duration' })).toEqual({ duration_minutes: 150 })
  })
  it('sends both times and the next-day flag when switching from a duration', () => {
    expect(patchBody('time', duration, { ...duration, timing: 'startEnd', start: '09:00', end: '10:00' })).toEqual({
      start_time: '09:00',
      end_time: '10:00',
      end_next_day: false,
    })
  })
  it('sends nothing for the same duration written differently', () => {
    expect(patchBody('time', duration, { ...duration, duration: '2,5' })).toEqual({})
  })
})

describe('where a server error is shown', () => {
  it.each([
    ['timezone', 'invalid', 'startEnd', 'start'],
    ['duration_minutes', 'range', 'startEnd', 'end'],
    ['duration_minutes', 'exclusive', 'startEnd', 'nextDay'],
    ['end_next_day', 'invalid', 'startEnd', 'nextDay'],
    ['end_next_day', 'exclusive', 'duration', 'duration'],
    ['duration_minutes', 'range', 'duration', 'duration'],
  ] as const)('%s %s in %s mode goes under %s', (field, code, timing, slot) => {
    expect(slotFor(field, code, 'time', timing)).toBe(slot)
  })
  it('follows the part of a registration', () => {
    expect(slotFor('mileage.billable_override', 'invalid', 'both', 'duration')).toBe('mileageBillable')
    expect(slotFor('time.billable_override', 'invalid', 'both', 'duration')).toBe('timeBillable')
    expect(slotFor('mileage.purpose', 'required', 'both', 'duration')).toBe('purpose')
  })
  it('has no place for an unknown field', () => {
    expect(slotFor('route_id', 'unavailable', 'mileage', 'duration')).toBeNull()
  })
})

describe('return trip without a route', () => {
  const toggle = (distance: string, returnTrip: boolean, locale = 'en') => {
    const form = emptyForm({ distance, returnTrip })
    applyReturnTrip(form, [] as Route[], locale)
    return form.distance
  }
  it('doubles, and halves only an even number of meters', () => {
    expect(toggle('12', true)).toBe('24')
    expect(toggle('24', false)).toBe('12')
    expect(toggle('0.003', false)).toBe('0.003')
    expect(toggle('far', true)).toBe('far')
  })
  it('writes a Dutch decimal comma without grouping', () => {
    expect(toggle('600,25', true, 'nl')).toBe('1200,5')
    expect(kilometersText(32_500, 'nl')).toBe('32,5')
  })
})

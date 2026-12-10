import { describe, expect, it } from 'vitest'
import type { Route } from './catalog'
import { kilometersText } from './distance'
import { applyReturnTrip, emptyForm, localErrors, patchBody, slotFor, type EntryForm, type EntryMode } from './entryForm'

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

describe('what the browser refuses before asking the server', () => {
  const complete = {
    date: '2027-01-15',
    userId: 'user',
    projectId: 'project',
    workTypeId: 'work-type',
    duration: '2',
    description: 'Work',
    distance: '12',
    origin: 'Office',
    destination: 'Site',
    purpose: 'Visit',
  }
  const check = (mode: EntryMode, over: Partial<EntryForm> = {}, showPerson = false) => localErrors(mode, emptyForm({ ...complete, ...over }), { showPerson })
  const required = (...slots: string[]) => Object.fromEntries(slots.map((slot) => [slot, 'errors.required']))
  const blank = { date: '', userId: '', projectId: '', workTypeId: '', duration: '', description: ' ', distance: '', origin: '', destination: '  ', purpose: '' }

  it.each(['time', 'mileage', 'both'] as const)('accepts a complete %s form', (mode) => {
    expect(check(mode, {}, true)).toEqual({})
  })

  it('reports every required field of the mode at once', () => {
    const time = ['date', 'project', 'workType', 'duration', 'description']
    const mileage = ['distance', 'origin', 'destination', 'purpose']
    expect(check('time', blank)).toEqual(required(...time))
    expect(check('mileage', blank)).toEqual(required('date', 'project', ...mileage))
    expect(check('both', blank)).toEqual(required(...time, ...mileage))
  })

  it('asks for the person only when the form shows it', () => {
    expect(check('time', { userId: '' }, true)).toEqual(required('user'))
    expect(check('time', { userId: '' })).toEqual({})
  })

  it('refuses a date outside the calendar or the range', () => {
    expect(check('time', { date: '2027-02-30' })).toEqual({ date: 'errors.invalid' })
    expect(check('mileage', { date: '1999-12-31' })).toEqual({ date: 'errors.invalid' })
  })

  it('checks start and end instead of the duration', () => {
    const clock = { timing: 'startEnd', duration: '' } as const
    expect(check('time', clock)).toEqual(required('start', 'end'))
    expect(check('both', { ...clock, start: '00:00', end: '23:59' })).toEqual({})
    expect(check('time', { ...clock, start: '24:00', end: '9:00' })).toEqual({ start: 'errors.invalid', end: 'errors.invalid' })
    expect(check('time', { ...clock, start: '12:60', end: '12:00' })).toEqual({ start: 'errors.invalid' })
    expect(check('mileage', clock)).toEqual({})
  })

  it('keeps the duration and distance messages', () => {
    expect(check('time', { duration: 'soon' })).toEqual({ duration: 'duration.invalid' })
    expect(check('mileage', { distance: '1.0001' })).toEqual({ distance: 'errors.distancePrecision' })
  })

  // 𝄞 is one code point and two UTF-16 units.
  it.each([
    ['time', 'description', 2000],
    ['mileage', 'origin', 200],
    ['mileage', 'destination', 200],
    ['mileage', 'purpose', 500],
  ] as const)('counts %s %s up to %i code points after trimming', (mode, name, max) => {
    expect(check(mode, { [name]: `  ${'𝄞'.repeat(max)}  ` })).toEqual({})
    expect(check(mode, { [name]: `${'a'.repeat(max)}𝄞` })).toEqual({ [name]: 'errors.invalid' })
  })

  it('allows newlines in a description and a purpose only', () => {
    expect(check('both', { description: 'a\nb', purpose: 'a\nb' })).toEqual({})
    expect(check('mileage', { origin: 'a\nb', destination: 'a\nb' })).toEqual({ origin: 'errors.invalid', destination: 'errors.invalid' })
  })

  it('trims what the server trims', () => {
    // U+0085 is space to the server and a byte order mark is not.
    expect(check('mileage', { purpose: 'Visit\u0085' })).toEqual({})
    expect(check('time', { description: '\ufeff' })).toEqual({})
    expect(check('time', { description: '\u00a0\u2003' })).toEqual({ description: 'errors.required' })
  })

  it('refuses other control characters', () => {
    expect(check('both', { description: 'a\tb', origin: 'Office\tBuilding', destination: 'a\u0000b', purpose: 'a\u0085b' })).toEqual({
      description: 'errors.invalid',
      origin: 'errors.invalid',
      destination: 'errors.invalid',
      purpose: 'errors.invalid',
    })
  })
})

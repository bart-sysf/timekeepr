import { beforeEach, describe, expect, it } from 'vitest'
import { readLastEntry, writeLastEntry } from './lastEntry'

beforeEach(() => localStorage.clear())

describe('last entry', () => {
  it('is kept per user and organization', () => {
    writeLastEntry('u1', 'o1', { project_id: 'p1', work_type_id: 'w1' })
    expect(readLastEntry('u1', 'o1')).toEqual({ project_id: 'p1', work_type_id: 'w1' })
    expect(readLastEntry('u2', 'o1')).toEqual({ project_id: '', work_type_id: '' })
    expect(readLastEntry('u1', 'o2')).toEqual({ project_id: '', work_type_id: '' })
    expect(localStorage.getItem('timekeepr.lastEntry.u1.o1')).toBe('{"project_id":"p1","work_type_id":"w1"}')
  })

  it('keeps the work type when only mileage was saved', () => {
    writeLastEntry('u1', 'o1', { project_id: 'p1', work_type_id: 'w1' })
    writeLastEntry('u1', 'o1', { project_id: 'p2' })
    expect(readLastEntry('u1', 'o1')).toEqual({ project_id: 'p2', work_type_id: 'w1' })
  })

  it('ignores damaged storage', () => {
    localStorage.setItem('timekeepr.lastEntry.u1.o1', '{nope')
    expect(readLastEntry('u1', 'o1')).toEqual({ project_id: '', work_type_id: '' })
    localStorage.setItem('timekeepr.lastEntry.u1.o1', 'null')
    expect(readLastEntry('u1', 'o1')).toEqual({ project_id: '', work_type_id: '' })
  })
})

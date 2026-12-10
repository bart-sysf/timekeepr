import { describe, expect, it, vi } from 'vitest'
import { del, get, ok, post } from '@/test/api-mock'
import type { Project, WorkTypeRules } from './catalog'
import {
  createTime,
  deleteEntry,
  emptyFilters,
  exportUrl,
  filtersFromQuery,
  filtersToQuery,
  idempotencyKeys,
  journeyText,
  resolvePreview,
  type EntryFilters,
  type MileageEntry,
  listMembers,
} from './entries'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const id = '0193b6a2-0000-7000-8000-0000000000aa'

describe('filters and the URL', () => {
  const full: EntryFilters = {
    q: 'pipeline',
    kind: 'time',
    date_from: '2027-01-01',
    date_to: '2027-01-31',
    user_id: id,
    customer_id: 'none',
    project_id: id,
    work_type_id: id,
    state: 'unprocessed',
    sort: 'date_asc',
    offset: 50,
  }

  it('round-trips every filter', () => {
    expect(filtersFromQuery(filtersToQuery(full))).toEqual(full)
  })

  it('leaves out empty values and defaults', () => {
    expect(filtersToQuery(emptyFilters())).toEqual({})
  })

  it('drops what the API would reject', () => {
    const query = {
      q: 'x'.repeat(101),
      kind: 'other',
      date_from: '2027-02-29',
      date_to: '1999-12-31',
      user_id: 'none',
      customer_id: 'abc',
      project_id: id.toUpperCase(),
      work_type_id: '',
      state: 'all',
      sort: 'name',
      offset: '-1',
    }
    expect(filtersFromQuery(query)).toEqual(emptyFilters())
    expect(filtersFromQuery({ offset: '1.5' })).toEqual(emptyFilters())
  })

  it('counts runes, not code units, for the search length', () => {
    expect(filtersFromQuery({ q: '😀'.repeat(100) }).q).toBe('😀'.repeat(100))
  })

  it('exports with the filters but without sort and offset', () => {
    expect(exportUrl('org1', full)).toBe(
      `/api/v1/organizations/org1/exports/entries.csv?q=pipeline&kind=time&date_from=2027-01-01&date_to=2027-01-31&user_id=${id}&customer_id=none&project_id=${id}&work_type_id=${id}&state=unprocessed`,
    )
    expect(exportUrl('org1', emptyFilters())).toBe('/api/v1/organizations/org1/exports/entries.csv')
  })
})

describe('journey text', () => {
  const trip = { origin: 'Office', destination: 'Example Customer site', return_trip: false } as MileageEntry
  it('names both ends, and the way back for a return trip', () => {
    expect(journeyText(trip)).toBe('Office – Example Customer site')
    expect(journeyText({ ...trip, return_trip: true })).toBe('Office – Example Customer site – Office')
  })
})

describe('billability preview', () => {
  const project = { id: 'p1', time_billable_default: true, mileage_billable_default: false } as Project
  const rules: WorkTypeRules = {
    project_version: 1,
    items: [{ work_type: { id: 'w2', name: 'Meetings', archived: false }, override: false, effective_billable: false }],
  }

  it('lets the work type rule win over the project default for time', () => {
    expect(resolvePreview('time', project, rules, 'w1')).toBe(true)
    expect(resolvePreview('time', project, rules, 'w2')).toBe(false)
  })
  it('uses the mileage default for mileage', () => {
    expect(resolvePreview('mileage', project, rules, 'w2')).toBe(false)
  })
  it('is unknown without a project', () => {
    expect(resolvePreview('time', undefined, undefined, 'w1')).toBeNull()
  })
})

describe('idempotency keys', () => {
  it('keeps the key for the same request and renews it on a change or after success', () => {
    const keys = idempotencyKeys()
    const first = keys.keyFor({ description: 'a' })
    expect(keys.keyFor({ description: 'a' })).toBe(first)
    const changed = keys.keyFor({ description: 'b' })
    expect(changed).not.toBe(first)
    keys.reset()
    expect(keys.keyFor({ description: 'b' })).not.toBe(changed)
  })
})

describe('entry calls', () => {
  it('asks for former members only when told (R20)', async () => {
    get.mockResolvedValue(ok({ items: [] }))
    await listMembers('o1')
    expect(get).toHaveBeenLastCalledWith('/organizations/o1/members', {})
    await listMembers('o1', true)
    expect(get).toHaveBeenLastCalledWith('/organizations/o1/members', { params: { query: { include_removed: 'true' } } })
  })

  it('sends the key as a header and the version of a delete in the query', async () => {
    post.mockResolvedValue(ok({}, 201))
    await createTime('org1', { description: 'x' }, 'key-1')
    expect(post).toHaveBeenCalledWith('/organizations/org1/time-entries', { body: { description: 'x' }, headers: { 'Idempotency-Key': 'key-1' } })
    del.mockResolvedValue(ok({}))
    await deleteEntry('org1', 'mileage', 'e1', 3)
    expect(del).toHaveBeenCalledWith('/organizations/org1/mileage-entries/e1', { params: { query: { version: 3 } } })
  })
})

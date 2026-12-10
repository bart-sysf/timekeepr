import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n, setLocale } from '@/i18n'
import { emptyFilters, type Member } from '@/lib/entries'
import EntryFilters from './EntryFilters.vue'

beforeEach(() => setLocale('en'))

const member = (id: string, name: string, over: Partial<Member> = {}): Member => ({ id, username: id, display_name: name, disabled: false, removed: false, ...over })
const members = [member('a', 'Alice Example'), member('b', 'Bob Example', { removed: true }), member('c', 'Carol Example', { disabled: true }), member('d', 'Dan Example')]
const options = { members, customers: [], projects: [], workTypes: [], routes: [] }
const render = (props: { hideDates?: boolean } = {}) => mount(EntryFilters, { props: { filters: emptyFilters(), options, ...props }, global: { plugins: [i18n] } })

describe('EntryFilters', () => {
  it('hides the date fields with hideDates (R21)', () => {
    expect(render().find('[data-testid="filter-date-from"]').exists()).toBe(true)
    const wrapper = render({ hideDates: true })
    expect(wrapper.find('[data-testid="filter-date-from"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="filter-date-to"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="filter-kind"]').exists()).toBe(true)
  })

  it('names former members as such (R6)', () => {
    const labels = render()
      .findAll('[data-testid="filter-person"] option')
      .map((option) => option.text())
    expect(labels).toEqual(['All', 'Alice Example', 'Bob Example (former member)', 'Carol Example (disabled)', 'Dan Example'])
  })
})

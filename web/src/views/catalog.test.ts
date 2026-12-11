import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import App from '@/App.vue'
import { i18n, setLocale } from '@/i18n'
import type { Customer, Project, WorkTypeRules } from '@/lib/catalog'
import { resetSession } from '@/lib/session'
import { createAppRouter } from '@/router'
import { alice, backend, example, fail, get, ok, post, put } from '@/test/api-mock'

vi.mock('@/lib/api/client', async () => (await import('@/test/api-mock')).clientModule)

const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
})
beforeEach(() => {
  localStorage.clear()
  setLocale('en')
  resetSession()
  document.body.innerHTML = ''
})

const orgBase = `/organizations/${example.id}`
const stamp = '2027-01-04T09:00:00.000Z'

function customer(over: Partial<Customer> = {}): Customer {
  return { id: 'c1', name: 'Example Customer', notes: '', archived: false, active_project_count: 0, version: 1, created_at: stamp, updated_at: stamp, ...over }
}
function project(over: Partial<Project> = {}): Project {
  return {
    id: 'p1',
    name: 'Website maintenance',
    notes: '',
    customer: { id: 'c1', name: 'Example Customer', archived: false },
    time_billable_default: true,
    mileage_billable_default: true,
    archived: false,
    version: 1,
    created_at: stamp,
    updated_at: stamp,
    ...over,
  }
}

type Handler = (path: string, init?: { params?: { query?: Record<string, unknown> } }) => unknown

/** Mounts the app at `path` with the catalog GET routes answered by `routes`. */
async function mountAt(path: string, routes: Record<string, unknown | Handler>, orgs = [example]) {
  backend({ me: alice, orgs })
  const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
  get.mockImplementation(async (p: string, init?: { params?: { query?: Record<string, unknown> } }) => {
    if (p in routes) {
      const value = routes[p]
      return ok(typeof value === 'function' ? (value as Handler)(p, init) : value)
    }
    return base(p, init)
  })
  const router = createAppRouter(createMemoryHistory())
  void router.push(path)
  await router.isReady()
  const wrapper = mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

const list = <T,>(items: T[]) => ({ items, next_offset: null })

describe('customer list', () => {
  it('shows the active project count and an Archived marker in text', async () => {
    const { wrapper } = await mountAt('/o/example/customers?status=all', {
      [`${orgBase}/customers`]: list([customer({ active_project_count: 2 }), customer({ id: 'c2', name: 'Old Customer', archived: true })]),
    })
    const rows = wrapper.findAll('[data-testid="customers-table"] tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows[0]?.text()).toContain('Example Customer')
    expect(rows[0]?.text()).toContain('2')
    expect(rows[0]?.find('[data-testid="archived-badge"]').exists()).toBe(false)
    expect(rows[1]?.find('[data-testid="archived-badge"]').text()).toBe('Archived')
    expect(get).toHaveBeenCalledWith(`${orgBase}/customers`, expect.objectContaining({ params: { query: { status: 'all', limit: 500, offset: 0 } } }))
  })

  it('disables the write controls of an archived organization from the start', async () => {
    const { wrapper } = await mountAt('/o/example/customers', { [`${orgBase}/customers`]: list([]) }, [{ ...example, archived: true }])
    expect(wrapper.find('[data-testid="new-customer"]').attributes('disabled')).toBeDefined()
  })
})

describe('catalog search', () => {
  const projects = list([
    project({ id: 'p1', name: 'Website maintenance' }),
    project({ id: 'p2', name: 'Annual audit', customer: { id: 'c2', name: 'Café Noord', archived: false } }),
    project({ id: 'p3', name: 'Accounting', customer: { id: 'c2', name: 'Café Noord', archived: false } }),
    project({ id: 'p4', name: 'Office move', customer: null }),
  ])
  const groups = (wrapper: { findAll: (s: string) => { text: () => string }[] }) =>
    wrapper.findAll('[data-testid="project-group"]').map((g) => g.text())

  it('lists projects under their customer, internal last, and filters by project or customer', async () => {
    const { wrapper, router } = await mountAt('/o/example/projects', { [`${orgBase}/projects`]: projects, [`${orgBase}/customers`]: list([]) })
    const names = () => wrapper.findAll('[data-testid="project-group-name"]').map((n) => n.text())
    expect(names()).toEqual(['Café Noord', 'Example Customer', 'Internal'])
    expect(groups(wrapper)[0]).toMatch(/Café Noord.*2 projects.*Accounting.*Annual audit/s)
    expect(wrapper.find('[data-testid="project-group-name"]').attributes('href')).toBe('/o/example/customers/c2')

    await wrapper.find('[data-testid="catalog-search"]').setValue('cafe')
    await flushPromises()
    expect(router.currentRoute.value.query.q).toBe('cafe')
    expect(names()).toEqual(['Café Noord'])

    await wrapper.find('[data-testid="catalog-search"]').setValue('web')
    await flushPromises()
    expect(names()).toEqual(['Example Customer'])

    await wrapper.find('[data-testid="catalog-search"]').setValue('nothing here')
    await flushPromises()
    expect(wrapper.find('[data-testid="projects-table"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="catalog-no-match"]').text()).toBe('No projects or customers match “nothing here”.')

    await wrapper.find('[data-testid="catalog-search"]').setValue('')
    await flushPromises()
    expect(router.currentRoute.value.query.q).toBeUndefined()
    expect(names()).toHaveLength(3)
  })

  it('filters customers by name from the URL', async () => {
    const { wrapper } = await mountAt('/o/example/customers?q=noord', {
      [`${orgBase}/customers`]: list([customer(), customer({ id: 'c2', name: 'Café Noord' })]),
    })
    expect((wrapper.find('[data-testid="catalog-search"]').element as HTMLInputElement).value).toBe('noord')
    const rows = wrapper.findAll('[data-testid="customers-table"] tbody tr')
    expect(rows.map((r) => r.text())).toEqual([expect.stringContaining('Café Noord')])
  })
})

describe('customer detail', () => {
  const projects = list([project({ id: 'p1' }), project({ id: 'p2', name: 'Old work', archived: true })])

  it('asks for confirmation and states how many projects are archived with the customer', async () => {
    const { wrapper } = await mountAt('/o/example/customers/c1', {
      [`${orgBase}/customers/c1`]: customer({ active_project_count: 3, version: 4 }),
      [`${orgBase}/projects`]: projects,
    })
    post.mockResolvedValue(ok(customer({ archived: true, version: 5 })))
    await wrapper.find('[data-testid="archive-customer"]').trigger('click')
    expect(post).not.toHaveBeenCalledWith(expect.stringContaining('/archive'), expect.anything())
    expect(wrapper.find('[data-testid="archive-confirm-text"]').text()).toBe('Archive this customer and its 3 active projects?')
    await wrapper.findAll('form').find((f) => f.find('[data-testid="archive-confirm-text"]').exists())?.trigger('submit')
    await flushPromises()
    expect(post).toHaveBeenCalledWith(`${orgBase}/customers/c1/archive`, { body: { version: 4, archive_projects: true } })
  })

  it('archives a customer without active projects straight away', async () => {
    const { wrapper } = await mountAt('/o/example/customers/c1', {
      [`${orgBase}/customers/c1`]: customer(),
      [`${orgBase}/projects`]: list([]),
    })
    post.mockResolvedValue(ok(customer({ archived: true, version: 2 })))
    await wrapper.find('[data-testid="archive-customer"]').trigger('click')
    await flushPromises()
    expect(post).toHaveBeenCalledWith(`${orgBase}/customers/c1/archive`, { body: { version: 1 } })
  })

  it('shows only Restore for an archived customer and lists all its projects', async () => {
    const { wrapper } = await mountAt('/o/example/customers/c1', {
      [`${orgBase}/customers/c1`]: customer({ archived: true }),
      [`${orgBase}/projects`]: projects,
    })
    expect(wrapper.find('[data-testid="restore-customer"]').exists()).toBe(true)
    for (const id of ['edit-customer', 'archive-customer', 'new-project']) expect(wrapper.find(`[data-testid="${id}"]`).exists()).toBe(false)
    const rows = wrapper.findAll('[data-testid="customer-projects"] tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows[1]?.find('[data-testid="archived-badge"]').exists()).toBe(true)
    expect(get).toHaveBeenCalledWith(`${orgBase}/projects`, expect.objectContaining({ params: { query: { status: 'all', customer_id: 'c1', limit: 500, offset: 0 } } }))
  })

  it('shows the conflict alert on a stale restore and reloads on request', async () => {
    let version = 3
    const { wrapper } = await mountAt('/o/example/customers/c1', {
      [`${orgBase}/customers/c1`]: () => customer({ archived: true, version }),
      [`${orgBase}/projects`]: list([]),
    })
    post.mockResolvedValue({ error: { error: { code: 'version_conflict', message: 'x' } }, response: { status: 409 } })
    await wrapper.find('[data-testid="restore-customer"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="form-alert"]').text()).toContain('This item was changed elsewhere. Reload to see the latest version.')
    version = 4
    await wrapper.find('[data-testid="reload"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="form-alert"]').exists()).toBe(false)
  })
})

describe('project detail rules', () => {
  const rules = (override: boolean | null, version = 1): WorkTypeRules => ({
    project_version: version,
    items: [
      { work_type: { id: 'w1', name: 'Development', archived: false }, override: null, effective_billable: true },
      { work_type: { id: 'w2', name: 'Meetings', archived: false }, override, effective_billable: override ?? true },
    ],
  })

  function routes(p: Project, r: WorkTypeRules) {
    return {
      [`${orgBase}/projects/p1`]: p,
      [`${orgBase}/projects/p1/work-type-rules`]: r,
      [`${orgBase}/customers`]: list([customer()]),
    }
  }

  it('offers "Project default (Billable)" and saves a change with the project version', async () => {
    const { wrapper } = await mountAt('/o/example/projects/p1', routes(project(), rules(null)))
    const selects = wrapper.findAll<HTMLSelectElement>('[data-testid="rule-select"]')
    expect(selects).toHaveLength(2)
    expect(selects[0]?.findAll('option').map((o) => o.text())).toEqual(['Project default (Billable)', 'Billable', 'Not billable'])
    put.mockResolvedValue(ok(rules(false, 2)))
    await selects[1]?.setValue('false')
    await flushPromises()
    expect(put).toHaveBeenCalledWith(`${orgBase}/projects/p1/work-type-rules/w2`, { body: { version: 1, billable: false } })
    const effective = wrapper.findAll('[data-testid="rule-effective"]').map((c) => c.text())
    expect(effective).toEqual(['Billable', 'Not billable'])
  })

  it('shows the not-billable default in the select label', async () => {
    const { wrapper } = await mountAt('/o/example/projects/p1', routes(project({ time_billable_default: false }), rules(null)))
    expect(wrapper.find('[data-testid="rule-select"] option').text()).toBe('Project default (Not billable)')
  })

  it('freezes an archived project except resetting an existing override', async () => {
    const { wrapper } = await mountAt('/o/example/projects/p1', routes(project({ archived: true }), rules(false)))
    expect(wrapper.find('[data-testid="project-form"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="restore-project"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="archive-project"]').exists()).toBe(false)
    const [free, overridden] = wrapper.findAll<HTMLSelectElement>('[data-testid="rule-select"]')
    expect(free?.attributes('disabled')).toBeDefined()
    expect(overridden?.attributes('disabled')).toBeUndefined()
    expect(overridden?.findAll('option').map((o) => o.attributes('disabled') !== undefined)).toEqual([false, true, true])
    put.mockResolvedValue(ok(rules(null, 2)))
    await overridden?.setValue('')
    await flushPromises()
    expect(put).toHaveBeenCalledWith(`${orgBase}/projects/p1/work-type-rules/w2`, { body: { version: 1, billable: null } })
  })

  it('puts the select back and shows the alert when the server refuses', async () => {
    const { wrapper } = await mountAt('/o/example/projects/p1', routes(project(), rules(null)))
    put.mockResolvedValue(fail(500))
    await wrapper.findAll<HTMLSelectElement>('[data-testid="rule-select"]')[1]?.setValue('false')
    await flushPromises()
    expect(wrapper.find('[data-testid="form-alert"]').exists()).toBe(true)
    expect((wrapper.findAll<HTMLSelectElement>('[data-testid="rule-select"]')[1]?.element as HTMLSelectElement).value).toBe('')
  })
})

describe('detail back links', () => {
  const back = (wrapper: ReturnType<typeof mount>) => wrapper.find('section > [data-testid="back-link"]:first-child')

  it.each([
    ['customers', 'c1', '← Customers'],
    ['projects', 'p1', '← Projects'],
  ])('leads from a %s page to the plain list, also while loading', async (kind, id, label) => {
    backend({ me: alice, orgs: [example] })
    const base = get.getMockImplementation() as (p: string, i?: unknown) => Promise<unknown>
    get.mockImplementation((p: string, init?: unknown) => (p.startsWith(orgBase) ? new Promise(() => {}) : base(p, init)))
    const router = createAppRouter(createMemoryHistory())
    void router.push(`/o/example/${kind}/${id}`)
    await router.isReady()
    const wrapper = mount(App, { global: { plugins: [router, i18n] }, attachTo: document.body })
    mounted.push(wrapper)
    await flushPromises()
    expect(back(wrapper).text()).toBe(label)
    expect(back(wrapper).attributes('href')).toBe(`/o/example/${kind}`)
  })

  it('stays when the record does not exist or cannot load', async () => {
    const missing = await mountAt('/o/example/customers/c1', {})
    get.mockImplementation(async () => ({ error: { error: { code: 'not_found', message: 'x' } }, response: { status: 404 } }))
    await missing.router.push('/o/example/customers/c2')
    await flushPromises()
    expect(missing.wrapper.find('main').text()).toContain('Page not found')
    expect(back(missing.wrapper).attributes('href')).toBe('/o/example/customers')
    get.mockImplementation(async () => fail(500))
    await missing.router.push('/o/example/projects/p1')
    await flushPromises()
    expect(back(missing.wrapper).attributes('href')).toBe('/o/example/projects')
  })
})

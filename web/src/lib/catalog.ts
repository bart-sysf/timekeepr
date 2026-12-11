import { api } from '@/lib/api/client'
import type { components } from '@/lib/api/schema'
import { session, type Organization } from '@/lib/session'

type Schemas = components['schemas']
export type Customer = Schemas['Customer']
export type Project = Schemas['Project']
export type WorkType = Schemas['WorkType']
export type Route = Schemas['Route']
export type WorkTypeRules = Schemas['WorkTypeRules']
export type Kind = 'customers' | 'projects' | 'work-types' | 'routes'
export type Query = Record<string, string | number | undefined>

/** Why a write did not go through, as the forms show it. */
export type FailureKind = 'conflict' | 'archived' | 'fields' | 'notfound' | 'error'
export interface Failure {
  ok: false
  kind: FailureKind
  status: number
  code: string
  /** Server field errors: field name to code (`taken`, `unavailable`, …). */
  fields: Record<string, string>
  /** What a `selection_stale` refusal names. */
  items?: { kind: string; id: string; reason: string }[]
}
export type Outcome<T> = { ok: true; data: T } | Failure

interface ErrorBody {
  error?: { code?: string; fields?: { field: string; code: string }[]; items?: Failure['items'] }
}
type Raw = (path: string, init?: unknown) => Promise<{ data?: unknown; error?: unknown; response: { status: number } }>
type Method = 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE'

function failure(status: number, error: unknown): Failure {
  const body = (error ?? {}) as ErrorBody
  const code = body.error?.code ?? ''
  const fields: Record<string, string> = {}
  for (const f of body.error?.fields ?? []) fields[f.field] = f.code
  let kind: FailureKind = 'error'
  if (code === 'version_conflict') kind = 'conflict'
  else if (code === 'organization_archived') kind = 'archived'
  else if (status === 404) kind = 'notfound'
  else if (Object.keys(fields).length > 0) kind = 'fields'
  const result: Failure = { ok: false, kind, status, code, fields }
  if (code === 'selection_stale') result.items = body.error?.items ?? []
  return result
}

/** One API call. It never throws: a network failure is a failure of kind `error`. */
export async function call<T>(method: Method, path: string, init: { body?: unknown; query?: Query; headers?: Record<string, string> } = {}): Promise<Outcome<T>> {
  try {
    const options: { body?: unknown; params?: { query: Query }; headers?: Record<string, string> } = {}
    if (init.body !== undefined) options.body = init.body
    if (init.query) options.params = { query: init.query }
    if (init.headers) options.headers = init.headers
    const result = await (api[method] as unknown as Raw)(path, options)
    const status = result.response.status
    // 204 has no body to wait for.
    if (status >= 200 && status < 300 && (status === 204 || result.data !== undefined)) return { ok: true, data: result.data as T }
    return failure(status, result.error)
  } catch {
    return failure(0, undefined)
  }
}

const base = (orgId: string) => `/organizations/${orgId}`

interface Page<T> {
  items: T[]
  next_offset: number | null
}

/** Fetches every page of a list route by following `next_offset`. */
export async function listAll<T>(orgId: string, kind: Kind, query: Query = {}): Promise<Outcome<T[]>> {
  const items: T[] = []
  let offset: number | null = 0
  while (offset !== null) {
    const page: Outcome<Page<T>> = await call<Page<T>>('GET', `${base(orgId)}/${kind}`, { query: { ...query, limit: 500, offset } })
    if (!page.ok) return page
    items.push(...page.data.items)
    offset = page.data.next_offset
  }
  return { ok: true, data: items }
}

export function getRecord<T>(orgId: string, kind: Kind, id: string): Promise<Outcome<T>> {
  return call<T>('GET', `${base(orgId)}/${kind}/${id}`)
}

export function createRecord<T>(orgId: string, kind: Kind, body: object): Promise<Outcome<T>> {
  return call<T>('POST', `${base(orgId)}/${kind}`, { body })
}

export function updateRecord<T>(orgId: string, kind: Kind, id: string, version: number, body: object): Promise<Outcome<T>> {
  return call<T>('PATCH', `${base(orgId)}/${kind}/${id}`, { body: { version, ...body } })
}

export function archiveRecord<T>(orgId: string, kind: Kind, id: string, version: number, extra: object = {}): Promise<Outcome<T>> {
  return call<T>('POST', `${base(orgId)}/${kind}/${id}/archive`, { body: { version, ...extra } })
}

export function restoreRecord<T>(orgId: string, kind: Kind, id: string, version: number): Promise<Outcome<T>> {
  return call<T>('POST', `${base(orgId)}/${kind}/${id}/restore`, { body: { version } })
}

export function getRules(orgId: string, projectId: string): Promise<Outcome<WorkTypeRules>> {
  return call<WorkTypeRules>('GET', `${base(orgId)}/projects/${projectId}/work-type-rules`)
}

/** Sets (true/false) or clears (null) a project's override for a work type. */
export function setRule(orgId: string, projectId: string, workTypeId: string, version: number, billable: boolean | null): Promise<Outcome<WorkTypeRules>> {
  return call<WorkTypeRules>('PUT', `${base(orgId)}/projects/${projectId}/work-type-rules/${workTypeId}`, { body: { version, billable } })
}

/** Saves the organization's timezone and keeps the session's copy in step. */
export async function saveTimezone(org: Organization, timezone: string): Promise<Outcome<Organization>> {
  const result = await call<Organization>('PATCH', base(org.id), { body: { version: org.version, timezone } })
  if (result.ok) {
    const index = session.organizations.findIndex((o) => o.id === org.id)
    if (index >= 0) session.organizations[index] = result.data
  }
  return result
}

/** Text for search: lower case, without accents and surrounding space. */
const fold = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase().trim()

/** Whether every word of the search occurs in one of the texts. An empty search matches everything. */
export function matchesSearch(search: string, ...texts: string[]): boolean {
  const words = fold(search).split(/\s+/).filter(Boolean)
  const haystack = texts.map(fold).join('\n')
  return words.every((word) => haystack.includes(word))
}

export interface CustomerProjects {
  /** The customer's ID, or '' for internal projects. */
  key: string
  /** The customer's name, or null for internal projects. */
  name: string | null
  projects: Project[]
}

/** Projects per customer, both by name, with internal projects last. */
export function groupByCustomer(projects: Project[]): CustomerProjects[] {
  const groups = new Map<string, CustomerProjects>()
  for (const project of [...projects].sort((a, b) => a.name.localeCompare(b.name))) {
    const key = project.customer?.id ?? ''
    const group = groups.get(key) ?? { key, name: project.customer?.name ?? null, projects: [] }
    group.projects.push(project)
    groups.set(key, group)
  }
  return [...groups.values()].sort((a, b) => Number(a.name === null) - Number(b.name === null) || (a.name ?? '').localeCompare(b.name ?? ''))
}

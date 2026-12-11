// The choices of the entry form: active records, plus what an edited entry already has.
import type { Customer, Project, Route, WorkType } from '@/lib/catalog'
import type { Entry, Member } from '@/lib/entries'

/** Everything the Entries page loads once, archived and disabled records included. */
export interface EntryOptions {
  members: Member[]
  customers: Customer[]
  projects: Project[]
  workTypes: WorkType[]
  routes: Route[]
}

export interface Option {
  id: string
  label: string
}

type Translate = (key: string, values?: Record<string, unknown>) => string

const byName = <T extends { name: string }>(a: T, b: T) => a.name.localeCompare(b.name)

/** A name as the filters and history show it. */
export function refLabel(ref: { name: string; archived: boolean }, t: Translate): string {
  return ref.archived ? t('routes.archivedOption', { name: ref.name }) : ref.name
}

export function memberLabel(member: Member, t: Translate): string {
  return member.disabled ? t('entries.disabledOption', { name: member.display_name }) : member.display_name
}

/** A member in a list that may hold former members. */
export function memberOption(member: Member, t: Translate): string {
  return member.removed ? t('reports.formerOption', { name: member.display_name }) : memberLabel(member, t)
}

/** Person is only a question with more than one member who can still work. */
export const showsPerson = (members: Member[]): boolean => members.filter((m) => !m.disabled).length > 1

export function personOptions(members: Member[], currentId: string | undefined, t: Translate): Option[] {
  return members.filter((m) => !m.disabled || m.id === currentId).map((m) => ({ id: m.id, label: memberLabel(m, t) }))
}

export interface ProjectGroup {
  key: string
  label: string
  options: Option[]
}

/** Projects per customer, sorted by name, with internal projects last. */
export function projectGroups(projects: Project[], current: Entry | undefined, t: Translate): ProjectGroup[] {
  const shown = projects.filter((p) => !p.archived || p.id === current?.project.id).sort(byName)
  const groups = new Map<string, ProjectGroup>()
  for (const project of shown) {
    const key = project.customer?.id ?? ''
    const group = groups.get(key) ?? { key, label: project.customer?.name ?? t('projects.internal'), options: [] }
    group.options.push({ id: project.id, label: refLabel(project, t) })
    groups.set(key, group)
  }
  return [...groups.values()].sort((a, b) => Number(a.key === '') - Number(b.key === '') || a.label.localeCompare(b.label))
}

export function workTypeOptions(workTypes: WorkType[], current: Entry | undefined, t: Translate): Option[] {
  const currentId = current?.kind === 'time' ? current.work_type.id : undefined
  return workTypes
    .filter((w) => !w.archived || w.id === currentId)
    .sort(byName)
    .map((w) => ({ id: w.id, label: refLabel(w, t) }))
}

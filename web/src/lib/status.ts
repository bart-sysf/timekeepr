import type { LocationQuery } from 'vue-router'

export type StatusChoice = 'active' | 'archived' | 'all'
export const STATUS_CHOICES: StatusChoice[] = ['active', 'archived', 'all']

/** The status filter named by `?status=`; anything else means active. */
export function statusFromQuery(query: LocationQuery): StatusChoice {
  const value = Array.isArray(query.status) ? query.status[0] : query.status
  return STATUS_CHOICES.find((choice) => choice === value) ?? 'active'
}

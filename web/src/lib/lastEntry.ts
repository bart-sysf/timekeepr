export interface LastEntry {
  project_id: string
  work_type_id: string
}

const key = (userId: string, orgId: string) => `timekeepr.lastEntry.${userId}.${orgId}`

/** The project and work type this user last saved in this organization. */
export function readLastEntry(userId: string, orgId: string): LastEntry {
  try {
    const stored = JSON.parse(window.localStorage.getItem(key(userId, orgId)) ?? 'null') as Partial<LastEntry> | null
    return {
      project_id: typeof stored?.project_id === 'string' ? stored.project_id : '',
      work_type_id: typeof stored?.work_type_id === 'string' ? stored.work_type_id : '',
    }
  } catch {
    return { project_id: '', work_type_id: '' }
  }
}

/** Without a work type (a mileage save) the stored one stays. */
export function writeLastEntry(userId: string, orgId: string, used: { project_id: string; work_type_id?: string }): void {
  const value: LastEntry = { project_id: used.project_id, work_type_id: used.work_type_id ?? readLastEntry(userId, orgId).work_type_id }
  try {
    window.localStorage.setItem(key(userId, orgId), JSON.stringify(value))
  } catch {
    // Storage can be blocked; the selects then start empty.
  }
}

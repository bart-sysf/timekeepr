import { reactive } from 'vue'
import { getRules, type WorkTypeRules } from '@/lib/catalog'

/** Work type rules per project, fetched once for the life of the page. */
export function useWorkTypeRules() {
  const rules = reactive(new Map<string, WorkTypeRules>())
  const pending = new Set<string>()

  async function ensure(orgId: string, projectId: string): Promise<void> {
    if (!projectId || rules.has(projectId) || pending.has(projectId)) return
    pending.add(projectId)
    const result = await getRules(orgId, projectId)
    pending.delete(projectId)
    if (result.ok) rules.set(projectId, result.data)
  }

  /** After a refused save the rules may be stale. */
  function refresh(orgId: string, projectId: string): Promise<void> {
    rules.delete(projectId)
    return ensure(orgId, projectId)
  }

  return { rules, ensure, refresh }
}

export type RulesCache = ReturnType<typeof useWorkTypeRules>

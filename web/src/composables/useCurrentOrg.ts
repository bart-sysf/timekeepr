import { computed, onMounted, ref, watchEffect, type ComputedRef, type Ref } from 'vue'
import { useRoute } from 'vue-router'
import { writeLastOrg } from '@/lib/lastOrganization'
import { refreshOrganizations, session, type Organization } from '@/lib/session'

/**
 * The organization named by the route's `orgSlug`. An unknown slug may be a new
 * membership, so the list is refreshed once on mount before giving up.
 */
export function useCurrentOrg(): { org: ComputedRef<Organization | undefined>; checking: Ref<boolean> } {
  const route = useRoute()
  const org = computed(() => session.organizations.find((o) => o.slug === route.params.orgSlug))
  const checking = ref(!org.value)

  onMounted(async () => {
    if (!org.value) await refreshOrganizations()
    checking.value = false
  })
  watchEffect(() => {
    if (org.value) writeLastOrg(org.value.slug)
  })
  return { org, checking }
}

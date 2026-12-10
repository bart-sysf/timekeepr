<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { writeLastOrg } from '@/lib/lastOrganization'
import { session } from '@/lib/session'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const current = computed(() => session.organizations.find((o) => o.slug === route.params.orgSlug))

function label(org: { name: string; archived: boolean }): string {
  return org.archived ? `${org.name} (${t('organization.archived')})` : org.name
}

function onChange(event: Event) {
  const slug = (event.target as HTMLSelectElement).value
  writeLastOrg(slug)
  void router.push(`/o/${slug}`)
}
</script>

<template>
  <div
    v-if="current"
    class="org-switcher"
  >
    <template v-if="session.organizations.length > 1">
      <label
        class="org-label"
        for="org-switcher"
      >{{ t('organization.label') }}</label>
      <select
        id="org-switcher"
        :value="current.slug"
        data-testid="org-switcher"
        @change="onChange"
      >
        <option
          v-for="org in session.organizations"
          :key="org.id"
          :value="org.slug"
        >
          {{ label(org) }}
        </option>
      </select>
    </template>
    <p
      v-else
      class="org-name"
      :title="current.name"
      data-testid="org-name"
    >
      <span class="org-label">{{ t('organization.label') }}: </span><span class="org-name-text">{{ current.name }}</span>
      <span
        v-if="current.archived"
        class="badge"
      >{{ t('organization.archived') }}</span>
    </p>
  </div>
</template>

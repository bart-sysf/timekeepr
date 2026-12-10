<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import ApiTokensSection from '@/components/ApiTokensSection.vue'
import OrganizationSection from '@/components/OrganizationSection.vue'
import RoutesSection from '@/components/RoutesSection.vue'
import WorkTypesSection from '@/components/WorkTypesSection.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import NotFoundView from './NotFoundView.vue'

const { t } = useI18n()
const { org, checking } = useCurrentOrg()
</script>

<template>
  <div v-if="org">
    <h1>{{ t('orgSettings.title') }}</h1>
    <p
      v-if="org.archived"
      class="muted"
    >
      {{ t('catalog.readOnlyArchivedOrg') }}
    </p>
    <div class="settings-sections">
      <OrganizationSection :org="org" />
      <WorkTypesSection :org="org" />
      <RoutesSection :org="org" />
      <ApiTokensSection :org="org" />
    </div>
  </div>
  <NotFoundView v-else-if="!checking" />
</template>

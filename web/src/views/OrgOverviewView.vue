<script setup lang="ts">
import { computed, onMounted, ref, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { writeLastOrg } from '@/lib/lastOrganization'
import { refreshOrganizations, session } from '@/lib/session'
import NotFoundView from './NotFoundView.vue'

const { t } = useI18n()
const route = useRoute()
const slug = String(route.params.orgSlug)
const org = computed(() => session.organizations.find((o) => o.slug === slug))
// An unknown slug may be a new membership: look again once before giving up.
const checking = ref(!org.value)

onMounted(async () => {
  if (!org.value) await refreshOrganizations()
  checking.value = false
})
watchEffect(() => {
  if (org.value) writeLastOrg(org.value.slug)
})
</script>

<template>
  <section v-if="org">
    <h1>{{ t('overview.title') }}</h1>
    <p class="muted">
      {{ t('overview.empty') }}
    </p>
  </section>
  <NotFoundView v-else-if="!checking" />
</template>

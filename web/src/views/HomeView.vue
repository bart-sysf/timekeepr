<script setup lang="ts">
import { computed, onBeforeMount } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { readLastOrg } from '@/lib/lastOrganization'
import { session } from '@/lib/session'

const { t } = useI18n()
const router = useRouter()

const target = computed(() => {
  const list = session.organizations
  const last = readLastOrg()
  return list.find((o) => o.slug === last)?.slug ?? list[0]?.slug
})

onBeforeMount(() => {
  if (target.value) void router.replace(`/o/${target.value}`)
})
</script>

<template>
  <section v-if="!target">
    <h1>{{ t('noOrganization.title') }}</h1>
    <p class="muted">
      {{ t('noOrganization.body') }}
    </p>
  </section>
</template>

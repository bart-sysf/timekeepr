<script setup lang="ts">
import { watchEffect } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppShell from '@/components/AppShell.vue'
import { session } from '@/lib/session'
import UnavailableView from '@/views/UnavailableView.vue'

// Keep the tab title in step with the language.
const route = useRoute()
const { t, locale } = useI18n()
watchEffect(() => {
  void locale.value
  const key = route.meta.titleKey as string | undefined
  if (key) document.title = `${t(key)} · TimeKeepr`
})
</script>

<template>
  <UnavailableView v-if="session.status === 'error'" />
  <RouterView v-else-if="route.meta.layout === 'bare'" />
  <AppShell v-else-if="session.status !== 'unknown'">
    <RouterView :key="String(route.params.orgSlug ?? route.path)" />
  </AppShell>
</template>

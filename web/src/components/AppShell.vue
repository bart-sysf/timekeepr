<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api } from '@/lib/api/client'
import { session } from '@/lib/session'
import OrganizationSwitcher from './OrganizationSwitcher.vue'
import SettingsMenu from './SettingsMenu.vue'
import ToastHost from './ToastHost.vue'

const { t } = useI18n()
const route = useRoute()
const currentOrg = computed(() => session.organizations.find((o) => o.slug === route.params.orgSlug))
const version = ref<string | null>(null)

onMounted(async () => {
  try {
    const { data } = await api.GET('/meta')
    version.value = data?.version ?? null
  } catch {
    version.value = null
  }
})
</script>

<template>
  <div class="shell">
    <a
      class="skip-link"
      href="#main"
      data-testid="skip-link"
    >{{ t('shell.skipToContent') }}</a>
    <header class="shell-header">
      <p class="brand">
        {{ t('app.name') }}
      </p>
      <OrganizationSwitcher />
      <nav
        v-if="currentOrg"
        class="primary-nav"
        :aria-label="t('nav.label')"
      >
        <RouterLink
          :to="`/o/${currentOrg.slug}`"
          data-overview
        >{{ t('nav.overview') }}</RouterLink>
        <RouterLink :to="`/o/${currentOrg.slug}/week`">{{ t('nav.week') }}</RouterLink>
        <RouterLink :to="`/o/${currentOrg.slug}/entries`">{{ t('nav.entries') }}</RouterLink>
        <RouterLink :to="`/o/${currentOrg.slug}/customers`">{{ t('nav.customers') }}</RouterLink>
        <RouterLink :to="`/o/${currentOrg.slug}/projects`">{{ t('nav.projects') }}</RouterLink>
      </nav>
      <SettingsMenu />
    </header>
    <main
      id="main"
      class="shell-main"
      tabindex="-1"
    >
      <slot />
    </main>
    <ToastHost />
    <footer class="shell-footer">
      <p
        v-if="version"
        data-testid="app-version"
      >
        {{ t('footer.version', { version }) }}
      </p>
    </footer>
  </div>
</template>

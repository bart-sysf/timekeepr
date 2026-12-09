<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/lib/api/client'
import LanguageSwitch from './LanguageSwitch.vue'
import ThemeSwitch from './ThemeSwitch.vue'

const { t } = useI18n()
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
      <nav
        class="primary-nav"
        :aria-label="t('nav.label')"
      >
        <RouterLink to="/">{{ t('nav.overview') }}</RouterLink>
      </nav>
      <div class="controls">
        <ThemeSwitch />
        <LanguageSwitch />
      </div>
    </header>
    <main
      id="main"
      class="shell-main"
      tabindex="-1"
    >
      <slot />
    </main>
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

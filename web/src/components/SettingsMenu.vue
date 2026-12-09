<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { logout, session } from '@/lib/session'
import LanguageSwitch from './LanguageSwitch.vue'
import ThemeSwitch from './ThemeSwitch.vue'

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const orgSlug = computed(() => (typeof route.params.orgSlug === 'string' ? route.params.orgSlug : ''))
const menu = ref<HTMLDetailsElement>()

async function onLogout() {
  close()
  await logout()
  await router.push('/login')
}

function close(restoreFocus = false) {
  if (!menu.value?.open) return
  menu.value.open = false
  if (restoreFocus) menu.value.querySelector('summary')?.focus()
}
function onOutside(event: Event) {
  if (!menu.value?.contains(event.target as Node)) close()
}
function onToggle() {
  if (menu.value?.open) document.addEventListener('pointerdown', onOutside)
  else document.removeEventListener('pointerdown', onOutside)
}
function onFocusOut(event: FocusEvent) {
  const next = event.relatedTarget as Node | null
  if (next && !menu.value?.contains(next)) close()
}
onBeforeUnmount(() => document.removeEventListener('pointerdown', onOutside))
</script>

<template>
  <details
    ref="menu"
    class="settings-menu"
    data-testid="settings-menu"
    @toggle="onToggle"
    @keydown.esc="close(true)"
    @focusout="onFocusOut"
  >
    <summary>
      <svg
        viewBox="0 0 16 16"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        aria-hidden="true"
      >
        <path d="M2 4h12M2 8h12M2 12h12" />
        <circle
          cx="5"
          cy="4"
          r="1.5"
          fill="var(--color-shell-hover)"
        />
        <circle
          cx="11"
          cy="8"
          r="1.5"
          fill="var(--color-shell-hover)"
        />
        <circle
          cx="6"
          cy="12"
          r="1.5"
          fill="var(--color-shell-hover)"
        />
      </svg>
      {{ t('settings.label') }}
    </summary>
    <div class="settings-panel">
      <div
        v-if="session.status === 'authenticated' && session.me"
        class="account"
        data-testid="account"
      >
        <p class="account-name">
          {{ t('account.signedInAs', { name: session.me.display_name }) }}
        </p>
        <button
          type="button"
          class="button button-secondary"
          data-testid="logout"
          @click="onLogout"
        >
          {{ t('account.logout') }}
        </button>
      </div>
      <RouterLink
        v-if="orgSlug"
        :to="`/o/${orgSlug}/settings`"
        class="settings-link"
        data-testid="org-settings-link"
        @click="close()"
      >
        {{ t('orgSettings.title') }}
      </RouterLink>
      <ThemeSwitch />
      <LanguageSwitch />
    </div>
  </details>
</template>

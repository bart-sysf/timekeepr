<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useDisclosure } from '@/composables/useDisclosure'
import { logout, session } from '@/lib/session'
import LanguageSwitch from './LanguageSwitch.vue'
import ThemeSwitch from './ThemeSwitch.vue'

const { t } = useI18n()
const router = useRouter()
/** Signed out it only holds theme and language, so it is a settings menu there. */
const signedIn = computed(() => session.status === 'authenticated')
const menu = ref<HTMLDetailsElement>()
const { close, onToggle, onFocusOut } = useDisclosure(menu)

async function onLogout() {
  close()
  await logout()
  await router.push('/login')
}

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
        v-if="signedIn"
        viewBox="0 0 16 16"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        aria-hidden="true"
      >
        <circle
          cx="8"
          cy="5.5"
          r="2.75"
        />
        <path d="M2.5 14c.8-2.8 3-4.25 5.5-4.25S12.7 11.2 13.5 14" />
      </svg>
      <svg
        v-else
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
      <span class="menu-label">{{ signedIn ? t('account.menu') : t('settings.label') }}</span>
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
      <ThemeSwitch />
      <LanguageSwitch />
    </div>
  </details>
</template>

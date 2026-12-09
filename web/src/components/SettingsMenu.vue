<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import LanguageSwitch from './LanguageSwitch.vue'
import ThemeSwitch from './ThemeSwitch.vue'

const { t } = useI18n()
const menu = ref<HTMLDetailsElement>()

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
      <ThemeSwitch />
      <LanguageSwitch />
    </div>
  </details>
</template>

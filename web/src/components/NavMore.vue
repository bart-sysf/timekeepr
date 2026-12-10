<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useDisclosure } from '@/composables/useDisclosure'

/** The destinations that move out of the bar on phones. */
defineProps<{ links: { section: string; to: string; label: string }[] }>()
const { t } = useI18n()
const route = useRoute()
const menu = ref<HTMLDetailsElement>()
const { close, onToggle, onFocusOut } = useDisclosure(menu)
</script>

<template>
  <details
    ref="menu"
    class="nav-more"
    :class="{ 'is-active': route.meta.section }"
    data-testid="nav-more"
    @toggle="onToggle"
    @keydown.esc="close(true)"
    @focusout="onFocusOut"
  >
    <summary>{{ t('nav.more') }}</summary>
    <div class="nav-more-panel">
      <RouterLink
        v-for="link in links"
        :key="link.section"
        :to="link.to"
        :class="{ 'is-section': route.meta.section === link.section }"
        @click="close()"
      >
        {{ link.label }}
      </RouterLink>
    </div>
  </details>
</template>

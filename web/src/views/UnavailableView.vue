<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { reload } from '@/lib/session'

const { t } = useI18n()
const router = useRouter()

async function retry() {
  await reload()
  await router.replace(router.currentRoute.value.fullPath)
}
</script>

<template>
  <main
    class="unavailable"
    data-testid="unavailable"
  >
    <h1>{{ t('unavailable.title') }}</h1>
    <p class="muted">
      {{ t('unavailable.body') }}
    </p>
    <button
      type="button"
      class="button"
      @click="retry"
    >
      {{ t('unavailable.retry') }}
    </button>
  </main>
</template>

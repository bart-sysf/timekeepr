<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { BillingState } from '@/lib/billing'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'

defineProps<{ state: BillingState; count: number; minutes: number; meters: number }>()
const emit = defineEmits<{ clear: []; act: [] }>()
const { t, n, locale } = useI18n()
const bar = ref<HTMLElement>()
let observer: ResizeObserver | undefined

// Scrolling a focused row into view, and the end of the page on phones, must clear the bar.
function measure() {
  const root = document.documentElement
  const height = `${(bar.value?.offsetHeight ?? 0) + 8}px`
  root.style.setProperty('--billing-bar-height', height)
  root.style.scrollPaddingBlockEnd = height
}
onMounted(() => {
  measure()
  if (typeof ResizeObserver === 'undefined' || !bar.value) return
  observer = new ResizeObserver(measure)
  observer.observe(bar.value)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  document.documentElement.style.removeProperty('--billing-bar-height')
  document.documentElement.style.scrollPaddingBlockEnd = ''
})
</script>

<template>
  <div
    ref="bar"
    class="billing-bar"
    role="region"
    :aria-label="t('billing.selectionRegion')"
    data-testid="billing-action-bar"
  >
    <p class="billing-bar-count">
      {{ t('billing.selected', { n: n(count, 'decimal') }) }}
    </p>
    <p class="muted">
      {{ t('week.sumLine', { hours: formatDuration(minutes), km: formatKilometers(meters, locale) }) }}
    </p>
    <div class="billing-bar-actions">
      <button
        type="button"
        class="button button-secondary"
        data-testid="billing-clear"
        @click="emit('clear')"
      >
        {{ t('billing.clear') }}
      </button>
      <button
        type="button"
        class="button"
        :data-testid="state === 'processed' ? 'billing-reopen' : 'billing-process'"
        @click="emit('act')"
      >
        {{ state === 'processed' ? t('billing.reopen') : t('billing.markProcessed') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { quantityLabel, sum, type WeekEntry } from '@/lib/week'

// The content of a cell: markers, the sum and the number of entries.
const props = defineProps<{ entries: WeekEntry[]; id: string }>()
const { t, locale } = useI18n()
const first = computed(() => props.entries[0])
const single = computed(() => (props.entries.length === 1 ? first.value : undefined))
const timed = computed(() => single.value?.kind === 'time' && single.value.timing !== null)
const processed = computed(() => !!single.value && single.value.processed_at !== null)
const value = computed(() => (first.value ? quantityLabel(first.value.kind, sum(props.entries), locale.value) : ''))
</script>

<template>
  <span
    :id="id"
    class="week-value-content"
  >
    <svg
      v-if="processed"
      class="week-icon"
      viewBox="0 0 16 16"
      role="img"
      :aria-label="t('week.processed')"
    >
      <path d="M4.5 7V5a3.5 3.5 0 0 1 7 0v2M3.5 7h9v6.5h-9z" />
    </svg>
    <svg
      v-if="timed"
      class="week-icon"
      viewBox="0 0 16 16"
      role="img"
      :aria-label="t('week.timed')"
    >
      <circle
        cx="8"
        cy="8"
        r="6"
      />
      <path d="M8 4.5V8l2.5 1.5" />
    </svg>
    <span>{{ value }}</span>
    <span
      v-if="entries.length > 1"
      class="week-count"
      :aria-label="t('week.entries', { n: entries.length })"
    >{{ entries.length }}</span>
  </span>
</template>

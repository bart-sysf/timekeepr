<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { isEntryDate } from '@/lib/entries'
import { formatDate } from '@/lib/formatDate'
import { PERIODS, type Period, type Range, type ReportState } from '@/lib/reports'

const props = defineProps<{ period: Period; dateFrom: string; dateTo: string; range: Range }>()
const emit = defineEmits<{ change: [patch: Partial<ReportState>] }>()
const { t, locale } = useI18n()
const uid = useId()

// The date inputs keep their own value, so a half-typed date is not overwritten.
const from = ref('')
const to = ref('')
watch(() => props.dateFrom, (value) => (from.value = value), { immediate: true })
watch(() => props.dateTo, (value) => (to.value = value), { immediate: true })

const MESSAGES = { incomplete: 'reports.periodIncomplete', order: 'entries.dateOrder', too_long: 'reports.periodTooLong' } as const
const error = computed(() => (props.range.ok ? '' : t(MESSAGES[props.range.reason])))

function onDate(field: 'date_from' | 'date_to', value: string) {
  if (value === '' || isEntryDate(value)) emit('change', { [field]: value })
}
/** A date the report cannot use must not stay on screen as if it applied. */
function onBlur() {
  if (from.value && !isEntryDate(from.value)) from.value = props.dateFrom
  if (to.value && !isEntryDate(to.value)) to.value = props.dateTo
}
</script>

<template>
  <div
    class="report-period"
    data-testid="reports-period"
  >
    <div class="field">
      <label :for="`${uid}-period`">{{ t('reports.period') }}</label>
      <select
        :id="`${uid}-period`"
        :value="period"
        @change="emit('change', { period: ($event.target as HTMLSelectElement).value as Period })"
      >
        <option
          v-for="option in PERIODS"
          :key="option"
          :value="option"
        >
          {{ t(`reports.periods.${option}`) }}
        </option>
      </select>
    </div>
    <template v-if="period === 'custom'">
      <div class="field">
        <label :for="`${uid}-from`">{{ t('entries.dateFrom') }}</label>
        <input
          :id="`${uid}-from`"
          v-model="from"
          type="date"
          min="2000-01-01"
          max="2099-12-31"
          data-testid="reports-from"
          @change="onDate('date_from', from)"
          @blur="onBlur"
        >
      </div>
      <div class="field">
        <label :for="`${uid}-to`">{{ t('entries.dateTo') }}</label>
        <input
          :id="`${uid}-to`"
          v-model="to"
          type="date"
          min="2000-01-01"
          max="2099-12-31"
          :aria-invalid="error ? 'true' : undefined"
          :aria-describedby="error ? `${uid}-error` : undefined"
          data-testid="reports-to"
          @change="onDate('date_to', to)"
          @blur="onBlur"
        >
      </div>
      <p
        v-if="error"
        :id="`${uid}-error`"
        class="field-error report-period-error"
        data-testid="reports-period-error"
      >
        {{ error }}
      </p>
    </template>
    <p
      v-else-if="range.ok"
      class="muted report-range"
    >
      {{ formatDate(range.from, locale) }} – {{ formatDate(range.to, locale) }}
    </p>
  </div>
</template>

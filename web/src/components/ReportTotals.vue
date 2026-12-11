<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useWide } from '@/composables/useWide'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import { formatPercent, monthLabel, type Breakdown, type BreakdownGroup } from '@/lib/reports'
import ArchivedBadge from './ArchivedBadge.vue'

const props = defineProps<{ report: Breakdown }>()
const { t, locale } = useI18n()
const uid = useId()
// Below 40rem the rows are cards, so there is nothing to scroll or to focus.
const wide = useWide()

const hours = (minutes: number) => formatDuration(minutes)
const km = (meters: number) => formatKilometers(meters, locale.value)
const percent = (bp: number | null) => (bp === null ? '–' : formatPercent(bp, locale.value))

const LEDGER = ['reports.total', 'reports.billable', 'reports.nonBillable', 'reports.processed', 'reports.unprocessed'] as const
const ledger = computed(() => {
  const { time, mileage } = props.report.totals
  return [
    { label: 'reports.hours', cells: [time.total_minutes, time.billable_minutes, time.non_billable_minutes, time.processed_minutes, time.unprocessed_minutes].map(hours) },
    { label: 'reports.km', cells: [mileage.total_meters, mileage.billable_meters, mileage.non_billable_meters, mileage.processed_meters, mileage.unprocessed_meters].map(km) },
  ]
})

const groupColumn = computed(() => (props.report.group_by === 'project' ? t('reports.column.project') : t(`reports.group.${props.report.group_by}`)))
const columns = computed(() => {
  const time = ['reports.hours', 'reports.billable', 'reports.nonBillable', 'reports.unprocessed', 'reports.utilization']
  return (props.report.mileage_excluded ? time : [...time, 'reports.km', 'reports.billableKm', 'reports.unprocessedKm']).map((key) => t(key))
})

function cells({ time, mileage, utilization_bp }: Pick<BreakdownGroup, 'time' | 'mileage' | 'utilization_bp'>): string[] {
  const list = [hours(time.total_minutes), hours(time.billable_minutes), hours(time.non_billable_minutes), hours(time.unprocessed_minutes), percent(utilization_bp)]
  if (props.report.mileage_excluded) return list
  return [...list, km(mileage.total_meters), km(mileage.billable_meters), km(mileage.unprocessed_meters)]
}

function label(group: BreakdownGroup): string {
  switch (props.report.group_by) {
    case 'month':
      return monthLabel(group.key, locale.value)
    case 'customer':
      return group.key === 'none' ? t('projects.internal') : group.name
    case 'project':
      return `${group.customer?.name ?? t('projects.internal')} › ${group.name}`
    default:
      return group.name
  }
}

const empty = computed(() => props.report.group_by !== 'month' && props.report.totals.time.total_minutes === 0 && props.report.totals.mileage.total_meters === 0)
</script>

<template>
  <section
    class="report-panel report-ledger"
    data-testid="reports-totals"
  >
    <table class="records report-table">
      <caption>{{ t('reports.periodTotals') }}</caption>
      <thead>
        <tr>
          <td />
          <th
            v-for="column in LEDGER"
            :key="column"
            scope="col"
            class="num"
          >
            {{ t(column) }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="row in ledger"
          :key="row.label"
        >
          <th scope="row">
            {{ t(row.label) }}
          </th>
          <td
            v-for="(value, index) in row.cells"
            :key="index"
            class="num"
            :data-label="t(LEDGER[index]!)"
          >
            {{ value }}
          </td>
        </tr>
      </tbody>
    </table>
    <p class="report-utilization">
      <strong>{{ t('reports.utilization') }} {{ percent(report.totals.utilization_bp) }}</strong> <span class="muted">· {{ t('reports.utilizationNote') }}</span>
    </p>
  </section>
  <section
    class="report-panel"
    data-testid="reports-groups"
  >
    <p
      v-if="empty"
      class="muted report-empty"
      data-testid="reports-empty"
    >
      {{ t('reports.empty') }}
    </p>
    <div
      v-else
      class="report-scroll"
      :tabindex="wide ? 0 : undefined"
      :role="wide ? 'region' : undefined"
      :aria-labelledby="wide ? `${uid}-groups` : undefined"
    >
      <table class="records report-table report-wide">
        <caption :id="`${uid}-groups`">
          {{ t(`reports.byGroup.${report.group_by}`) }}
        </caption>
        <thead>
          <tr>
            <th scope="col">
              {{ groupColumn }}
            </th>
            <th
              v-for="column in columns"
              :key="column"
              scope="col"
              class="num"
            >
              {{ column }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="group in report.groups"
            :key="group.key"
          >
            <th scope="row">
              {{ label(group) }}
              <template v-if="group.archived">
                <span
                  v-if="report.group_by === 'user'"
                  class="badge"
                >{{ t('reports.formerMember') }}</span>
                <ArchivedBadge v-else />
              </template>
            </th>
            <td
              v-for="(value, index) in cells(group)"
              :key="index"
              class="num"
              :data-label="columns[index]"
            >
              {{ value }}
            </td>
          </tr>
        </tbody>
        <tfoot>
          <tr>
            <th scope="row">
              {{ t('reports.total') }}
            </th>
            <td
              v-for="(value, index) in cells(report.totals)"
              :key="index"
              class="num"
              :data-label="columns[index]"
            >
              {{ value }}
            </td>
          </tr>
        </tfoot>
      </table>
    </div>
  </section>
</template>

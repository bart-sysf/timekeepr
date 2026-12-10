<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useWide } from '@/composables/useWide'
import { formatKilometers } from '@/lib/distance'
import { journeyText, type Member } from '@/lib/entries'
import { formatDate } from '@/lib/formatDate'
import { monthLabel, type Trip, type TripLog } from '@/lib/reports'

const props = defineProps<{ log: TripLog; members: Member[]; showDriver: boolean }>()
const { t, n, locale } = useI18n()
const uid = useId()
// Below 40rem the rows are cards, so there is nothing to scroll or to focus.
const wide = useWide()

const km = (meters: number) => formatKilometers(meters, locale.value)
const trips = (count: number) => t('reports.trips.count', { n: n(count, 'decimal') }, count)
const columns = computed(() => (props.showDriver ? 7 : 6))
const former = computed(() => new Set(props.members.filter((m) => m.removed).map((m) => m.id)))
const months = computed(() => props.log.months.map((month) => ({ ...month, trips: props.log.trips.filter((trip) => trip.work_date.startsWith(month.month)) })))
const STATES: Record<Trip['state'], string> = { processed: 'entries.stateProcessed', unprocessed: 'entries.stateOpen', non_billable: 'entries.stateNonBillable' }
const project = (trip: Trip) => `${trip.customer?.name ?? t('projects.internal')} › ${trip.project.name}`
</script>

<template>
  <section class="report-panel">
    <div
      class="report-scroll"
      :tabindex="wide ? 0 : undefined"
      :role="wide ? 'region' : undefined"
      :aria-labelledby="wide ? `${uid}-trips` : undefined"
    >
      <table
        class="records report-table report-wide report-trips"
        data-testid="reports-trips"
      >
        <caption :id="`${uid}-trips`">
          {{ t('reports.trips.caption', { trips: trips(log.trip_count), km: km(log.total_meters) }) }}
        </caption>
        <thead>
          <tr>
            <th scope="col">
              {{ t('reports.trips.date') }}
            </th>
            <th
              v-if="showDriver"
              scope="col"
            >
              {{ t('reports.trips.driver') }}
            </th>
            <th scope="col">
              {{ t('reports.trips.route') }}
            </th>
            <th scope="col">
              {{ t('reports.trips.purpose') }}
            </th>
            <th scope="col">
              {{ t('reports.column.project') }}
            </th>
            <th
              scope="col"
              class="num"
            >
              {{ t('reports.km') }}
            </th>
            <th scope="col">
              {{ t('reports.trips.status') }}
            </th>
          </tr>
        </thead>
        <tbody
          v-for="month in months"
          :key="month.month"
        >
          <tr class="report-month">
            <th
              :colspan="columns"
              scope="rowgroup"
            >
              <span class="report-month-line">
                <span>{{ monthLabel(month.month, locale) }}</span>
                <span>{{ month.trip_count ? t('reports.trips.monthSum', { trips: trips(month.trip_count), km: km(month.total_meters) }) : t('reports.trips.none') }}</span>
              </span>
            </th>
          </tr>
          <tr
            v-for="trip in month.trips"
            :key="trip.id"
          >
            <td
              class="nowrap"
              :data-label="t('reports.trips.date')"
            >
              {{ formatDate(trip.work_date, locale) }}
            </td>
            <td
              v-if="showDriver"
              :data-label="t('reports.trips.driver')"
            >
              <span>
                {{ trip.user.display_name }}
                <span
                  v-if="former.has(trip.user.id)"
                  class="badge"
                >{{ t('reports.formerMember') }}</span>
              </span>
            </td>
            <td :data-label="t('reports.trips.route')">
              {{ journeyText(trip) }}
            </td>
            <td :data-label="t('reports.trips.purpose')">
              {{ trip.purpose }}
            </td>
            <td :data-label="t('reports.column.project')">
              {{ project(trip) }}
            </td>
            <td
              class="num"
              :data-label="t('reports.km')"
            >
              {{ km(trip.distance_meters) }}
            </td>
            <td
              class="report-state"
              :data-label="t('reports.trips.status')"
            >
              {{ t(STATES[trip.state]) }}
            </td>
          </tr>
        </tbody>
        <tfoot>
          <tr>
            <th
              :colspan="columns - 2"
              scope="row"
            >
              {{ t('reports.trips.periodTotal') }}
            </th>
            <td
              class="num"
              :data-label="t('reports.km')"
            >
              {{ km(log.total_meters) }}
            </td>
            <td :data-label="t('reports.view.trips')">
              {{ trips(log.trip_count) }}
            </td>
          </tr>
        </tfoot>
      </table>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { BillingGroup, BillingTotals } from '@/lib/billing'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import ArchivedBadge from './ArchivedBadge.vue'

defineProps<{ groups: BillingGroup[]; totals: BillingTotals }>()
const emit = defineEmits<{ project: [id: string] }>()
const { t, n, locale } = useI18n()

type Sums = Pick<BillingGroup, 'time_count' | 'time_minutes' | 'mileage_count' | 'mileage_meters'>
const hours = (sums: Sums) => (sums.time_count === 0 ? '–' : formatDuration(sums.time_minutes))
const km = (sums: Sums) => (sums.mileage_count === 0 ? '–' : formatKilometers(sums.mileage_meters, locale.value))
const count = (sums: Sums) => n(sums.time_count + sums.mileage_count, 'decimal')
</script>

<template>
  <table
    class="billing-groups"
    data-testid="billing-groups"
  >
    <caption>{{ t('billing.byProject') }}</caption>
    <thead>
      <tr>
        <th scope="col">
          {{ t('billing.colProject') }}
        </th>
        <th
          scope="col"
          class="num"
        >
          {{ t('billing.colHours') }}
        </th>
        <th
          scope="col"
          class="num"
        >
          {{ t('billing.colKm') }}
        </th>
        <th
          scope="col"
          class="num"
        >
          {{ t('billing.colEntries') }}
        </th>
      </tr>
    </thead>
    <tbody>
      <tr
        v-for="group in groups"
        :key="group.project.id"
      >
        <th scope="row">
          {{ group.customer?.name ?? t('projects.internal') }}<ArchivedBadge v-if="group.customer?.archived" /> ›
          <button
            type="button"
            class="link-button"
            data-testid="billing-group-link"
            @click="emit('project', group.project.id)"
          >
            {{ group.project.name }}
          </button><ArchivedBadge v-if="group.project.archived" />
        </th>
        <td
          class="num"
          :data-label="t('billing.colHours')"
        >
          {{ hours(group) }}
        </td>
        <td
          class="num"
          :data-label="t('billing.colKm')"
        >
          {{ km(group) }}
        </td>
        <td
          class="num"
          :data-label="t('billing.colEntries')"
        >
          {{ count(group) }}
        </td>
      </tr>
    </tbody>
    <tfoot>
      <tr>
        <th scope="row">
          {{ t('billing.total') }}
        </th>
        <td
          class="num"
          :data-label="t('billing.colHours')"
        >
          {{ hours(totals) }}
        </td>
        <td
          class="num"
          :data-label="t('billing.colKm')"
        >
          {{ km(totals) }}
        </td>
        <td
          class="num"
          :data-label="t('billing.colEntries')"
        >
          {{ count(totals) }}
        </td>
      </tr>
    </tfoot>
  </table>
</template>

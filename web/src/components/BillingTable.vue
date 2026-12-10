<script setup lang="ts">
import { computed, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { isSelected, pageState, type Selection } from '@/lib/billing'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import { journeyText, stateLabel, type Entry } from '@/lib/entries'
import { formatDate } from '@/lib/formatDate'
import ArchivedBadge from './ArchivedBadge.vue'

const props = defineProps<{ entries: Entry[]; selection: Selection; selectable: boolean; showPerson: boolean }>()
const emit = defineEmits<{ toggle: [entry: Entry]; togglePage: [] }>()
const { t, locale } = useI18n()
const checked = computed(() => pageState(props.selection, props.entries))

const quantity = (entry: Entry) =>
  entry.kind === 'time' ? formatDuration(entry.duration_minutes) : t('routes.km', { value: formatKilometers(entry.distance_meters, locale.value) })
const label = (entry: Entry) => t('billing.selectRow', { date: formatDate(entry.work_date, locale.value), project: entry.project.name, quantity: quantity(entry) })

// A refused check leaves the selection as it was, so the box has to be put back by hand.
async function onRow(entry: Entry, event: Event) {
  const box = event.target as HTMLInputElement
  emit('toggle', entry)
  await nextTick()
  box.checked = isSelected(props.selection, entry)
}
async function onPage(event: Event) {
  const box = event.target as HTMLInputElement
  emit('togglePage')
  await nextTick()
  box.checked = checked.value === 'all'
  box.indeterminate = checked.value === 'some'
}
</script>

<template>
  <table
    class="records billing-table"
    :class="{ selectable }"
    data-testid="billing-table"
  >
    <thead>
      <tr>
        <th
          v-if="selectable"
          scope="col"
          class="check-column"
        >
          <input
            type="checkbox"
            :aria-label="t('billing.selectPage')"
            :checked="checked === 'all'"
            :indeterminate.prop="checked === 'some'"
            data-testid="billing-page-check"
            @change="onPage"
          >
        </th>
        <th scope="col">
          {{ t('entries.date') }}
        </th>
        <th
          v-if="showPerson"
          scope="col"
        >
          {{ t('entries.person') }}
        </th>
        <th scope="col">
          {{ t('billing.colProject') }}
        </th>
        <th scope="col">
          {{ t('billing.colText') }}
        </th>
        <th
          scope="col"
          class="num"
        >
          {{ t('entries.quantity') }}
        </th>
        <th scope="col">
          {{ t('entries.state') }}
        </th>
      </tr>
    </thead>
    <tbody>
      <tr
        v-for="entry in entries"
        :key="entry.id"
        :class="{ selected: selectable && isSelected(selection, entry) }"
      >
        <td
          v-if="selectable"
          class="check-column"
        >
          <input
            type="checkbox"
            :aria-label="label(entry)"
            :checked="isSelected(selection, entry)"
            data-testid="billing-row-check"
            @change="onRow(entry, $event)"
          >
        </td>
        <td class="when nowrap">
          {{ formatDate(entry.work_date, locale) }}
        </td>
        <td
          v-if="showPerson"
          class="who"
        >
          {{ entry.user.display_name }}
        </td>
        <td class="what">
          <div class="cell">
            <span>{{ entry.customer?.name ?? t('projects.internal') }} › {{ entry.project.name }}<ArchivedBadge v-if="entry.project.archived" /></span>
            <span
              v-if="entry.kind === 'time'"
              class="muted cell-sub"
            >{{ entry.work_type.name }}<ArchivedBadge v-if="entry.work_type.archived" /></span>
            <span
              v-else
              class="muted cell-sub"
            >{{ journeyText(entry) }}</span>
          </div>
        </td>
        <td class="text">
          <div class="cell entry-text">
            {{ entry.kind === 'time' ? entry.description : entry.purpose }}
          </div>
        </td>
        <td class="qty num nowrap">
          {{ quantity(entry) }}
        </td>
        <td class="state">
          {{ stateLabel(entry, t) }}
        </td>
      </tr>
    </tbody>
  </table>
</template>

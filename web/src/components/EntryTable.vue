<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useWide } from '@/composables/useWide'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import { journeyText, stateLabel, type Entry, type EntryFilters } from '@/lib/entries'
import { formatDate } from '@/lib/formatDate'
import ArchivedBadge from './ArchivedBadge.vue'
import EntryActions, { type EntryAction } from './EntryActions.vue'

const props = defineProps<{ entries: Entry[]; sort: EntryFilters['sort']; showPerson: boolean; readOnly: boolean }>()
const emit = defineEmits<{ sort: []; act: [action: EntryAction, entry: Entry] }>()
const { t, locale } = useI18n()
const wide = useWide()
const ascending = computed(() => props.sort === 'date_asc')

const quantity = (entry: Entry) =>
  entry.kind === 'time' ? formatDuration(entry.duration_minutes) : t('routes.km', { value: formatKilometers(entry.distance_meters, locale.value) })
const actionsLabel = (entry: Entry) => `${t('entries.actions')}: ${formatDate(entry.work_date, locale.value)}, ${entry.project.name}, ${quantity(entry)}`
</script>

<template>
  <div
    class="table-scroll"
    :tabindex="wide ? 0 : undefined"
    :role="wide ? 'region' : undefined"
    :aria-label="wide ? t('entries.title') : undefined"
  >
    <table
      class="records entries-table"
      data-testid="entries-table"
    >
      <thead>
        <tr>
          <th
            scope="col"
            class="sort-column"
            :aria-sort="ascending ? 'ascending' : 'descending'"
          >
            <button
              type="button"
              class="sort-button"
              data-testid="sort-date"
              @click="emit('sort')"
            >
              {{ t('entries.date') }}
              <svg
                viewBox="0 0 16 16"
                fill="none"
                stroke="currentColor"
                stroke-width="1.5"
                aria-hidden="true"
              >
                <path :d="ascending ? 'M8 13V3M4 7l4-4 4 4' : 'M8 3v10M4 9l4 4 4-4'" />
              </svg>
            </button>
          </th>
          <th scope="col">
            {{ t('entries.kind') }}
          </th>
          <th
            v-if="showPerson"
            scope="col"
          >
            {{ t('entries.person') }}
          </th>
          <th scope="col">
            {{ t('entries.project') }}
          </th>
          <th scope="col">
            {{ t('entries.workTypeOrJourney') }}
          </th>
          <th scope="col">
            {{ t('entries.descriptionOrPurpose') }}
          </th>
          <th
            scope="col"
            class="num"
          >
            {{ t('entries.quantity') }}
          </th>
          <th scope="col">
            {{ t('entries.billable') }}
          </th>
          <th scope="col">
            <span class="sr-only">{{ t('entries.actions') }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="entry in entries"
          :key="entry.id"
        >
          <td
            class="nowrap cell-date"
            :data-label="t('entries.date')"
          >
            {{ formatDate(entry.work_date, locale) }}
          </td>
          <td
            class="cell-kind"
            :data-label="t('entries.kind')"
          >
            <span class="entry-kind">
              <svg
                viewBox="0 0 16 16"
                fill="none"
                stroke="currentColor"
                stroke-width="1.5"
                aria-hidden="true"
              >
                <template v-if="entry.kind === 'time'">
                  <circle
                    cx="8"
                    cy="8"
                    r="6"
                  />
                  <path d="M8 5v3l2 1.5" />
                </template>
                <path
                  v-else
                  d="M5 2 3 14M11 2l2 12M8 3v2M8 7v2M8 11v2"
                />
              </svg>
              {{ entry.kind === 'time' ? t('entries.kindTime') : t('entries.kindMileage') }}
            </span>
          </td>
          <td
            v-if="showPerson"
            class="cell-person"
            :data-label="t('entries.person')"
          >
            {{ entry.user.display_name }}
          </td>
          <td
            class="cell-project"
            :data-label="t('entries.project')"
          >
            <div class="cell">
              <span>{{ entry.project.name }}<ArchivedBadge v-if="entry.project.archived" /></span>
              <span class="muted cell-sub">{{ entry.customer?.name ?? t('projects.internal') }}</span>
            </div>
          </td>
          <td
            class="cell-work"
            :data-label="t('entries.workTypeOrJourney')"
          >
            <div class="cell">
              <span v-if="entry.kind === 'time'">{{ entry.work_type.name }}<ArchivedBadge v-if="entry.work_type.archived" /></span>
              <span v-else>{{ journeyText(entry) }}</span>
            </div>
          </td>
          <td
            class="cell-text"
            :data-label="t('entries.descriptionOrPurpose')"
          >
            <div
              class="cell entry-text"
              :title="entry.kind === 'time' ? entry.description : entry.purpose"
            >
              {{ entry.kind === 'time' ? entry.description : entry.purpose }}
            </div>
          </td>
          <td
            class="num nowrap cell-qty"
            :data-label="t('entries.quantity')"
            data-testid="quantity"
          >
            {{ quantity(entry) }}
          </td>
          <td
            class="cell-state"
            :data-label="t('entries.billable')"
          >
            {{ stateLabel(entry, t) }}
          </td>
          <td class="actions-cell">
            <EntryActions
              :entry="entry"
              :read-only="readOnly"
              :label="actionsLabel(entry)"
              @act="(action) => emit('act', action, entry)"
            />
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

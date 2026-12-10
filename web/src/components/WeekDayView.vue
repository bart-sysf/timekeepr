<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useWeekCells } from '@/composables/useWeekCells'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import {
  dayHeader,
  dayLong,
  isoWeek,
  rowArchived,
  rowSubtitle,
  rowTitle,
  type CellContext,
  type CellRef,
  type Editing,
  type Row,
  type Sections,
  type Week,
} from '@/lib/week'
import WeekCellEditor from './WeekCellEditor.vue'
import WeekCellValue from './WeekCellValue.vue'
import WeekPrompt from './WeekPrompt.vue'

const props = defineProps<{ week: Week; rows: Sections; context: CellContext; editing: Editing | null; summary: string }>()
const emit = defineEmits<{
  activate: [cell: CellRef]
  text: [value: string]
  commit: [move: number]
  cancel: []
  discard: []
  blur: [cell: CellRef]
  save: [text: string]
  removeRow: [rowKey: string]
}>()
const { t, locale } = useI18n()
const cells = useWeekCells(() => props.context)
const idBase = useId()
const root = ref<HTMLElement>()

const today = computed(() => props.week.days.indexOf(props.week.today))
const selected = ref(0)
watch(
  () => `${props.week.user.id} ${props.week.start}`,
  () => (selected.value = Math.max(0, today.value)),
  { immediate: true },
)
/** The editor belongs to the day on screen. */
function select(day: number) {
  if (day === selected.value) return
  if (props.editing) emit('discard')
  selected.value = day
}
const date = computed(() => props.week.days[selected.value] ?? props.week.start)
const sections = computed(() => [
  { kind: 'time', title: t('week.time'), empty: t('week.noTimeRows'), rows: props.rows.time },
  { kind: 'mileage', title: t('week.mileage'), empty: t('week.noMileageRows'), rows: props.rows.mileage },
])

const sumLine = (minutes: number, meters: number) => t('week.sumLine', { hours: formatDuration(minutes), km: formatKilometers(meters, locale.value) })
const isEditing = (row: Row) => props.editing?.rowKey === row.key && props.editing.day === selected.value

/** The day view shows one day, so only the row matters. */
function focusCell(rowKey: string) {
  ;[...(root.value?.querySelectorAll<HTMLElement>('[data-testid="week-value"]') ?? [])].find((el) => el.dataset.row === rowKey)?.focus()
}
defineExpose({ focusCell })
</script>

<template>
  <div
    ref="root"
    class="week-day-view"
    data-testid="week-day-view"
  >
    <div
      class="week-strip"
      role="group"
      :aria-label="t('week.days', { n: isoWeek(week.start) })"
    >
      <button
        v-for="(day, index) in week.totals.days"
        :key="day.date"
        type="button"
        data-testid="week-day"
        :data-day="index"
        :class="{ 'week-today': index === today }"
        :aria-pressed="index === selected"
        :aria-current="index === today ? 'date' : undefined"
        @click="select(index)"
      >
        <span class="week-strip-day">{{ dayHeader(day.date, locale) }}</span>
        <span class="week-strip-total">{{ day.time_minutes ? formatDuration(day.time_minutes) : '–' }}</span>
      </button>
    </div>
    <p class="week-sum">
      <span>{{ t('week.title') }}</span>
      <strong>{{ sumLine(week.totals.time_minutes, week.totals.mileage_meters) }}</strong>
    </p>
    <div class="week-day-head">
      <h2>{{ dayLong(date, locale) }}</h2>
      <strong>{{ sumLine(week.totals.days[selected]?.time_minutes ?? 0, week.totals.days[selected]?.mileage_meters ?? 0) }}</strong>
    </div>
    <div
      v-for="section in sections"
      :key="section.kind"
      class="week-panel week-day-section"
    >
      <h3>{{ section.title }}</h3>
      <p
        v-if="section.rows.length === 0"
        class="muted week-day-empty"
        :data-testid="`week-empty-${section.kind}`"
      >
        {{ section.empty }}
      </p>
      <ul v-else>
        <li
          v-for="(row, index) in section.rows"
          :key="row.key"
        >
          <span class="week-day-labels">
            <span class="week-row-title">
              {{ rowTitle(row) }}
              <span
                v-if="rowArchived(row)"
                class="week-tag"
              >{{ t('catalog.archived') }}</span>
              <span
                v-if="row.carried"
                class="week-tag"
              >{{ t('week.fromLastWeek') }}</span>
            </span>
            <span class="week-row-sub">{{ rowSubtitle(row, t('projects.internal')) }}</span>
          </span>
          <button
            v-if="row.local"
            type="button"
            class="week-remove"
            data-testid="week-remove"
            :aria-label="t('week.removeRow')"
            @click="emit('removeRow', row.key)"
          >
            <svg
              class="week-icon"
              viewBox="0 0 16 16"
              aria-hidden="true"
            >
              <path d="m4 4 8 8M12 4l-8 8" />
            </svg>
          </button>
          <div
            v-if="isEditing(row) && editing"
            class="week-day-edit"
          >
            <WeekCellEditor
              :editing="editing"
              :label="cells.label(row, selected, date)"
              @text="(value) => emit('text', value)"
              @commit="(direction) => emit('commit', direction)"
              @cancel="emit('cancel')"
              @blur="emit('blur', { rowKey: row.key, day: selected })"
            />
          </div>
          <button
            v-else
            type="button"
            class="week-day-value"
            data-testid="week-value"
            :class="{
              'week-blank': cells.entries(row, selected).length === 0,
              'week-locked': cells.locked(row, selected),
              'week-closed': cells.action(row, selected) === 'closed',
            }"
            :data-row="row.key"
            :title="cells.title(row, selected)"
            :aria-label="cells.label(row, selected, date)"
            :aria-describedby="cells.entries(row, selected).length ? `${idBase}-${section.kind}-${index}` : undefined"
            :aria-disabled="cells.action(row, selected) === 'closed' ? 'true' : undefined"
            @click="emit('activate', { rowKey: row.key, day: selected })"
          >
            <WeekCellValue
              v-if="cells.entries(row, selected).length"
              :id="`${idBase}-${section.kind}-${index}`"
              :entries="cells.entries(row, selected)"
            />
            <span v-else>–</span>
          </button>
          <WeekPrompt
            v-if="isEditing(row) && editing?.prompt"
            :kind="row.kind"
            :summary="summary"
            :suggestions="row.descriptions"
            :error="editing.prompt.error"
            :busy="editing.busy"
            @save="(text) => emit('save', text)"
            @cancel="emit('cancel')"
          />
        </li>
      </ul>
    </div>
    <div class="week-day-actions">
      <slot />
    </div>
  </div>
</template>

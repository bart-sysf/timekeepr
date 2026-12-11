<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useWeekCells } from '@/composables/useWeekCells'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import {
  creatable,
  dayHeader,
  isoWeek,
  isUndoKey,
  rowArchived,
  rowSubtitle,
  rowTitle,
  sum,
  undoKeys,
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
  /** A click: a cell with entries opens its list, so another entry can be added. */
  open: [cell: CellRef]
  begin: [cell: CellRef, text: string]
  list: [cell: CellRef]
  clear: [cell: CellRef]
  text: [value: string]
  commit: [move: number]
  cancel: []
  blur: [cell: CellRef]
  save: [text: string]
  removeRow: [rowKey: string]
  undo: [cell: CellRef]
}>()
const { t, locale } = useI18n()
const cells = useWeekCells(() => props.context)
const legendId = useId()
const idBase = useId()
const table = ref<HTMLTableElement>()
const keys = undoKeys()

const all = computed(() => [...props.rows.time, ...props.rows.mileage])
const today = computed(() => props.week.days.indexOf(props.week.today))
const sections = computed(() => [
  { kind: 'time', title: t('week.time'), empty: t('week.noTimeRows'), rows: props.rows.time },
  { kind: 'mileage', title: t('week.mileage'), empty: t('week.noMileageRows'), rows: props.rows.mileage },
])

// The grid is one tab stop: the last focused cell, else today's in the first row.
const active = ref<CellRef | null>(null)
const stop = computed<CellRef>(() => {
  const current = active.value
  if (current && all.value.some((r) => r.key === current.rowKey)) return current
  return { rowKey: all.value[0]?.key ?? '', day: Math.max(0, today.value) }
})
const isStop = (row: Row, day: number) => stop.value.rowKey === row.key && stop.value.day === day

function focusCell(rowKey: string, day: number) {
  const target = [...(table.value?.querySelectorAll<HTMLElement>('[data-testid="week-cell"]') ?? [])].find(
    (el) => el.dataset.row === rowKey && el.dataset.day === String(day),
  )
  if (!target) return
  active.value = { rowKey, day }
  target.focus()
}
defineExpose({ focusCell })

function move(rowIndex: number, day: number) {
  const row = all.value[Math.min(all.value.length - 1, Math.max(0, rowIndex))]
  if (row) focusCell(row.key, Math.min(6, Math.max(0, day)))
}

function keydown(event: KeyboardEvent, row: Row, day: number) {
  const index = all.value.findIndex((r) => r.key === row.key)
  const cell = { rowKey: row.key, day }
  const { key, ctrlKey, metaKey, altKey, shiftKey } = event
  if (isUndoKey(event)) {
    event.preventDefault()
    emit('undo', cell)
    return
  }
  if (altKey || metaKey) return
  if (ctrlKey) {
    if (key !== 'Home' && key !== 'End') return
    event.preventDefault()
    move(key === 'Home' ? 0 : all.value.length - 1, key === 'Home' ? 0 : 6)
    return
  }
  const moves: Record<string, [number, number]> = {
    ArrowUp: [index - 1, day],
    ArrowDown: [index + 1, day],
    ArrowLeft: [index, day - 1],
    ArrowRight: [index, day + 1],
    Home: [index, 0],
    End: [index, 6],
  }
  const target = moves[key]
  if (target) {
    event.preventDefault()
    move(...target)
    return
  }
  const action = cells.action(row, day)
  const editable = action === 'inline' || action === 'create'
  if (key === 'Enter') {
    event.preventDefault()
    if (shiftKey && action === 'inline' && creatable(row, props.context)) emit('list', cell)
    else emit('activate', cell)
  } else if (key === 'F2' && editable) {
    event.preventDefault()
    emit('activate', cell)
  } else if ((key === 'Delete' || key === 'Backspace') && action === 'inline') {
    event.preventDefault()
    emit('clear', cell)
  } else if (editable && /^[0-9,.:hm]$/.test(key)) {
    event.preventDefault()
    emit('begin', cell, key)
  }
}

const isEditing = (row: Row, day: number) => props.editing?.rowKey === row.key && props.editing.day === day
const weekend = (day: number) => (day > 4 ? 'week-weekend' : undefined)
const total = (row: Row) => {
  const value = sum(row.cells.flat())
  if (!value) return ''
  return row.kind === 'time' ? formatDuration(value) : formatKilometers(value, locale.value)
}
const hours = (minutes: number) => (minutes ? formatDuration(minutes) : '')
const km = (meters: number) => (meters ? formatKilometers(meters, locale.value) : '')
</script>

<template>
  <div class="week-panel week-grid-view">
    <table
      ref="table"
      class="week-table"
      role="grid"
      data-testid="week-grid"
      :aria-label="t('week.gridLabel', { n: isoWeek(week.start), name: week.user.display_name })"
      :aria-describedby="legendId"
    >
      <colgroup>
        <col>
        <col
          v-for="date in week.days"
          :key="date"
          class="week-col-day"
        >
        <col class="week-col-total">
      </colgroup>
      <thead>
        <tr>
          <th
            scope="col"
            class="week-label-col"
          >
            <span class="sr-only">{{ t('week.row') }}</span>
          </th>
          <th
            v-for="(date, day) in week.days"
            :key="date"
            scope="col"
            :class="[weekend(day), { 'week-today': day === today }]"
            :aria-current="day === today ? 'date' : undefined"
          >
            {{ dayHeader(date, locale) }}
            <span
              v-if="day === today"
              class="week-today-tag"
            >{{ t('week.today') }}</span>
          </th>
          <th scope="col">
            {{ t('week.total') }}
          </th>
        </tr>
      </thead>
      <tbody
        v-for="section in sections"
        :key="section.kind"
      >
        <tr class="week-section">
          <th
            colspan="9"
            scope="rowgroup"
          >
            <h2>{{ section.title }}</h2>
          </th>
        </tr>
        <tr
          v-if="section.rows.length === 0"
          class="week-section-empty"
        >
          <td
            colspan="9"
            class="muted"
            :data-testid="`week-empty-${section.kind}`"
          >
            {{ section.empty }}
          </td>
        </tr>
        <tr
          v-for="(row, index) in section.rows"
          :key="row.key"
          class="week-row"
        >
          <th scope="row">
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
              <button
                v-if="row.local"
                type="button"
                class="week-remove"
                data-testid="week-remove"
                :tabindex="stop.rowKey === row.key ? 0 : -1"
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
            </span>
            <span class="week-row-sub">{{ rowSubtitle(row, t('projects.internal')) }}</span>
          </th>
          <td
            v-for="(date, day) in week.days"
            :key="date"
            role="gridcell"
            :class="weekend(day)"
          >
            <div
              v-if="isEditing(row, day) && editing"
              class="week-cell-edit"
              :data-day="day"
            >
              <WeekCellEditor
                :editing="editing"
                :label="cells.label(row, day, date)"
                @text="(value) => emit('text', value)"
                @commit="(direction) => emit('commit', direction)"
                @cancel="emit('cancel')"
                @blur="emit('blur', { rowKey: row.key, day })"
              />
              <WeekPrompt
                v-if="editing.prompt"
                :kind="row.kind"
                :summary="summary"
                :suggestions="row.descriptions"
                :error="editing.prompt.error"
                :busy="editing.busy"
                @save="(text) => emit('save', text)"
                @cancel="emit('cancel')"
              />
            </div>
            <button
              v-else
              type="button"
              class="week-cell"
              data-testid="week-cell"
              :class="{ 'week-locked': cells.locked(row, day), 'week-closed': cells.action(row, day) === 'closed' }"
              :data-row="row.key"
              :data-day="day"
              :tabindex="isStop(row, day) ? 0 : -1"
              :title="cells.title(row, day)"
              :aria-label="cells.label(row, day, date)"
              :aria-describedby="cells.entries(row, day).length ? `${idBase}-${section.kind}-${index}-${day}` : undefined"
              :aria-disabled="cells.action(row, day) === 'closed' ? 'true' : undefined"
              :aria-haspopup="['list', 'dialog'].includes(cells.action(row, day)) ? 'dialog' : undefined"
              @focus="active = { rowKey: row.key, day }"
              @click="emit('open', { rowKey: row.key, day })"
              @keydown="(event) => keydown(event, row, day)"
            >
              <WeekCellValue
                :id="`${idBase}-${section.kind}-${index}-${day}`"
                :entries="cells.entries(row, day)"
              />
            </button>
          </td>
          <td class="week-total-cell">
            {{ total(row) }}
          </td>
        </tr>
      </tbody>
      <tfoot>
        <tr>
          <th scope="row">
            {{ t('week.hoursPerDay') }}
          </th>
          <td
            v-for="(day, index) in week.totals.days"
            :key="day.date"
            class="week-total-cell"
            :class="weekend(index)"
          >
            {{ hours(day.time_minutes) }}
          </td>
          <td class="week-total-cell">
            {{ hours(week.totals.time_minutes) }}
          </td>
        </tr>
        <tr>
          <th scope="row">
            {{ t('week.kmPerDay') }}
          </th>
          <td
            v-for="(day, index) in week.totals.days"
            :key="day.date"
            class="week-total-cell"
            :class="weekend(index)"
          >
            {{ km(day.mileage_meters) }}
          </td>
          <td class="week-total-cell">
            {{ km(week.totals.mileage_meters) }}
          </td>
        </tr>
      </tfoot>
    </table>
    <div class="week-grid-actions">
      <slot />
      <p
        :id="legendId"
        class="week-legend"
      >
        <span><kbd>←↑→↓</kbd> {{ t('week.keys.move') }}</span>
        <span><kbd>0–9</kbd>/<kbd>Enter</kbd> {{ t('week.keys.enter') }}</span>
        <span><kbd>Del</kbd> {{ t('week.keys.clear') }}</span>
        <span><kbd>{{ keys }}</kbd> {{ t('week.keys.undo') }}</span>
        <span>
          <svg
            class="week-icon"
            viewBox="0 0 16 16"
            aria-hidden="true"
          >
            <circle
              cx="8"
              cy="8"
              r="6"
            />
            <path d="M8 4.5V8l2.5 1.5" />
          </svg>
          {{ t('week.legend.timed') }}
        </span>
        <span>
          <svg
            class="week-icon"
            viewBox="0 0 16 16"
            aria-hidden="true"
          >
            <path d="M4.5 7V5a3.5 3.5 0 0 1 7 0v2M3.5 7h9v6.5h-9z" />
          </svg>
          {{ t('week.legend.processed') }}
        </span>
      </p>
    </div>
  </div>
</template>

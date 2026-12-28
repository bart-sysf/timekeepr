<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import EntryEditDialog from '@/components/EntryEditDialog.vue'
import WeekCellDialog from '@/components/WeekCellDialog.vue'
import WeekDayView from '@/components/WeekDayView.vue'
import WeekGrid from '@/components/WeekGrid.vue'
import WeekRowDialog from '@/components/WeekRowDialog.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import { useFormState } from '@/composables/useFormState'
import { useMediaQuery } from '@/composables/useMediaQuery'
import { useWorkTypeRules } from '@/composables/useWorkTypeRules'
import { listAll, type Customer, type Failure, type Project, type Route, type WorkType } from '@/lib/catalog'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import {
  createMileage,
  createTime,
  deleteEntry,
  idempotencyKeys,
  listMembers,
  restoreEntry,
  updateEntry,
  UUID,
  type Entry,
  type EntryKind,
} from '@/lib/entries'
import { personOptions, showsPerson, type EntryOptions } from '@/lib/entryOptions'
import { writeLastEntry } from '@/lib/lastEntry'
import { session } from '@/lib/session'
import { dismissToast, showToast } from '@/lib/toast'
import {
  addDays,
  canGoBack,
  canGoForward,
  carryable,
  cellAction,
  creatable,
  dayShort,
  getWeek,
  isoWeek,
  isUndoKey,
  isWeekStart,
  localMileageKey,
  localRows,
  localTimeKey,
  mergeOrder,
  noLocalRows,
  orderOf,
  parseQuantity,
  pruneLocalRows,
  quantityLabel,
  quantityText,
  readLocalRows,
  rowQuantity,
  rowTitle,
  serverRows,
  undoKeys,
  weekRangeLabel,
  writeLocalRows,
  type CellRef,
  type Editing,
  type LocalMileageRow,
  type LocalRows,
  type LocalTimeRow,
  type Order,
  type Row,
  type Sections,
  type Week,
  type WeekEntry,
} from '@/lib/week'
import NotFoundView from './NotFoundView.vue'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const { org, checking } = useCurrentOrg()
// Every login puts a new object in the session, so a screen opened before a
// logout stores no rows any more, also after the next login.
const me = session.me
const sameLogin = () => session.me === me
const rules = useWorkTypeRules()
const wide = useMediaQuery('(min-width: 60rem)')

// The URL names the week and the person; unusable values leave it.
const text = (value: unknown): string => (typeof value === 'string' ? value : '')
const startParam = computed(() => (isWeekStart(text(route.query.start)) ? text(route.query.start) : ''))
const userParam = computed(() => (UUID.test(text(route.query.user)) ? text(route.query.user) : ''))
const queryOf = (start: string, user: string) => ({ ...(start ? { start } : {}), ...(user ? { user } : {}) })
const onWeekRoute = () => route.path.endsWith('/week')
watch(
  () => route.query,
  (query) => {
    if (!onWeekRoute()) return
    if ((query.start !== undefined && !startParam.value) || (query.user !== undefined && !userParam.value)) {
      void router.replace({ query: queryOf(startParam.value, userParam.value) })
    }
  },
  { immediate: true },
)

const options = ref<EntryOptions | null>(null)
const optionsFailed = ref(false)
const week = shallowRef<Week | null>(null)
const weekFailed = ref(false)
const lastStart = ref('')
const rows = shallowRef<Sections>({ time: [], mileage: [] })

// What this visit to a week remembers: the row order and the rows without entries.
let visit = ''
let order: Order | null = null
let local: LocalRows = noLocalRows()
const visitOf = (orgId: string, shown: Week) => `${orgId} ${shown.user.id} ${shown.start}`
const save = () => {
  if (sameLogin() && org.value && week.value) writeLocalRows(week.value.user.id, org.value.id, week.value.start, local)
}

function rebuild() {
  const orgId = org.value?.id
  const shown = week.value
  if (!orgId || !shown || !options.value) return
  if (visit !== visitOf(orgId, shown)) {
    visit = visitOf(orgId, shown)
    order = null
    local = readLocalRows(shown.user.id, orgId, shown.start)
  }
  local = pruneLocalRows(local, shown, options.value)
  save()
  show()
}
/** Redraws without pruning: the shown week may be older than the last write. */
function show() {
  const shown = week.value
  if (!shown || !options.value) return
  rows.value = mergeOrder(order, serverRows(shown), localRows(local, options.value, shown))
  order = orderOf(rows.value)
}

async function loadOptions() {
  const orgId = org.value?.id
  options.value = null
  optionsFailed.value = false
  if (!orgId) return
  const all = { status: 'all' }
  const [members, customers, projects, workTypes, routes] = await Promise.all([
    listMembers(orgId),
    listAll<Customer>(orgId, 'customers', all),
    listAll<Project>(orgId, 'projects', all),
    listAll<WorkType>(orgId, 'work-types', all),
    listAll<Route>(orgId, 'routes', all),
  ])
  if (org.value?.id !== orgId) return
  if (members.ok && customers.ok && projects.ok && workTypes.ok && routes.ok) {
    options.value = { members: members.data.items, customers: customers.data, projects: projects.data, workTypes: workTypes.data, routes: routes.data }
    rebuild()
  } else {
    optionsFailed.value = true
  }
}

let latest = 0
async function loadWeek() {
  const orgId = org.value?.id
  if (!orgId || !onWeekRoute()) return
  const request = ++latest
  const start = startParam.value || week.value?.start || ''
  const user = userParam.value
  weekFailed.value = false
  const result = await getWeek(orgId, { ...(start ? { start } : {}), ...(user ? { user_id: user } : {}) })
  if (request !== latest) return
  if (result.ok) {
    week.value = result.data
    lastStart.value = result.data.start
    rebuild()
  } else if (result.kind === 'notfound' && user) {
    await router.replace({ query: queryOf(startParam.value, '') })
  } else {
    week.value = null
    weekFailed.value = true
  }
}

function retry() {
  if (!options.value) void loadOptions()
  void loadWeek()
}

const editing = ref<Editing | null>(null)
const listCell = ref<CellRef | null>(null)
const editingEntry = ref<Entry | null>(null)
const rowDialog = ref<EntryKind | null>(null)
const layout = ref<{ focusCell: (rowKey: string, day: number) => void }>()
const form = useFormState()
const keys = idempotencyKeys()
const listError = ref('')
const adding = ref(false)

watch(
  () => org.value?.id,
  () => {
    lastStart.value = ''
    void loadOptions()
  },
  { immediate: true },
)
// What Ctrl+Z restores: this visit's grid deletions, newest last.
interface Deletion {
  orgId: string
  entry: WeekEntry
  version: number
  /** Where the grid deleted it; a delete from a cell's list has none. */
  cell?: CellRef
  toastId: number
}
let undoStack: Deletion[] = []

watch(
  [() => org.value?.id, startParam, userParam],
  () => {
    if (!onWeekRoute()) return
    undoStack = []
    editing.value = listCell.value = editingEntry.value = rowDialog.value = null
    week.value = null
    rows.value = { time: [], mileage: [] }
    visit = ''
    void loadWeek()
  },
  { immediate: true },
)

const context = computed(() => ({ orgArchived: org.value?.archived ?? false, userDisabled: week.value?.user.disabled ?? false }))
const writable = computed(() => !context.value.orgArchived && !context.value.userDisabled)

// The header follows the URL, so it stays while the next week loads.
const shownStart = computed(() => startParam.value || week.value?.start || lastStart.value)
const go = (start: string, user = userParam.value) => void router.push({ query: queryOf(start, user) })
const personId = computed(() => userParam.value || session.me?.id || '')
const people = computed(() => (options.value && showsPerson(options.value.members) ? personOptions(options.value.members, personId.value, t) : []))
const choosePerson = (event: Event) => {
  const id = (event.target as HTMLSelectElement).value
  go(startParam.value, id === session.me?.id ? '' : id)
}

const findRow = (rowKey: string): Row | undefined => [...rows.value.time, ...rows.value.mileage].find((r) => r.key === rowKey)
const entriesAt = (cell: CellRef): WeekEntry[] => findRow(cell.rowKey)?.cells[cell.day] ?? []
const clamp = (day: number) => Math.min(6, Math.max(0, day))
async function focusCell(rowKey: string, day: number) {
  await nextTick()
  layout.value?.focusCell(rowKey, clamp(day))
}

function begin(cell: CellRef, value: string, select = false) {
  editing.value = { ...cell, text: value, select, move: 1, error: '', busy: false, left: false, prompt: null }
}

function activate(cell: CellRef) {
  const row = findRow(cell.rowKey)
  if (!row) return
  const entries = entriesAt(cell)
  const action = cellAction(entries, row, context.value)
  const [entry] = entries
  if (action === 'create') begin(cell, '')
  else if (action === 'inline' && entry) begin(cell, quantityText(row.kind, rowQuantity(entry), locale.value), true)
  else if (action === 'dialog' && entry) editingEntry.value = entry
  else if (action === 'list') openList(cell)
}

/** A click or tap: a cell with entries opens its list, where an entry can be changed or another added. */
function openCell(cell: CellRef) {
  if (entriesAt(cell).length) openList(cell)
  else activate(cell)
}

/** Closes the editor and puts focus on a cell of its row. */
function finish(current: Editing, move: number) {
  editing.value = null
  void focusCell(current.rowKey, current.day + move)
}
/** After a save: leaves focus alone when it already moved on. */
function saved(current: Editing, move: number) {
  if (editing.value !== current) return
  if (current.left) editing.value = null
  else finish(current, move)
}
// A request under way can't be taken back, so its editor stays until the answer.
const cancel = () => {
  if (editing.value && !editing.value.busy) finish(editing.value, 0)
}
const discard = () => {
  if (!editing.value?.busy) editing.value = null
}
function blurred(cell: CellRef) {
  const current = editing.value
  if (current?.rowKey !== cell.rowKey || current.day !== cell.day || current.prompt) return
  if (current.busy) current.left = true
  else editing.value = null
}

/** A refused change of a stored entry: the shown week is stale. */
const stale = (failure: Failure) => failure.kind === 'conflict' || failure.code === 'entry_processed'
const staleToast = (failure: Failure) => showToast({ message: failure.kind === 'conflict' ? t('errors.versionConflict') : t('errors.entryProcessed') })

async function commit(move: number) {
  const current = editing.value
  const orgId = org.value?.id
  const row = current && findRow(current.rowKey)
  if (!current || !row || !orgId || current.busy || current.prompt) return
  const [entry] = entriesAt(current)
  if (current.text.trim() === '') {
    finish(current, 0)
    if (entry) await clear(current)
    return
  }
  const parsed = parseQuantity(row.kind, current.text)
  if (!parsed.ok) {
    current.error = t(parsed.messageKey)
    return
  }
  current.error = ''
  current.move = move
  if (!entry) {
    current.prompt = { value: parsed.value, error: '' }
    return
  }
  if (rowQuantity(entry) === parsed.value) {
    finish(current, move)
    return
  }
  const field = row.kind === 'time' ? 'duration_minutes' : 'distance_meters'
  current.busy = true
  const result = await updateEntry(orgId, row.kind, entry.id, entry.version, { [field]: parsed.value })
  if (result.ok) {
    await loadWeek()
    saved(current, move)
    return
  }
  current.busy = false
  if (result.status === 422) {
    form.reset()
    form.fail(result)
    const message = form.fieldError(field) || t('errors.generic')
    if (editing.value === current) current.error = message
    else showToast({ message })
  } else if (stale(result)) {
    saved(current, 0)
    staleToast(result)
    await loadWeek()
  } else {
    showToast({ message: t('errors.generic') })
  }
}

/** Registers one entry of a row; returns the message to show, or ''. */
async function create(row: Row, day: number, value: number, description: string): Promise<string> {
  const orgId = org.value?.id
  const shown = week.value
  const date = shown?.days[day]
  if (!orgId || !shown || !date) return t('errors.generic')
  const common = { user_id: shown.user.id, project_id: row.project.id }
  const body =
    row.kind === 'time'
      ? { ...common, work_type_id: row.workType.id, work_date: date, duration_minutes: value, description }
      : { ...common, work_date: date, distance_meters: value, origin: row.origin, destination: row.destination, return_trip: row.returnTrip, purpose: description }
  const key = keys.keyFor(body)
  const result = await (row.kind === 'time' ? createTime : createMileage)(orgId, body, key)
  if (!result.ok) {
    if (result.status !== 422) return t('errors.generic')
    form.reset()
    form.fail(result)
    return (
      form.fieldError(row.kind === 'time' ? 'description' : 'purpose') ||
      form.fieldError('project_id', 'work_type_id', 'user_id', 'work_date') ||
      form.fieldError(row.kind === 'time' ? 'duration_minutes' : 'distance_meters') ||
      t('errors.generic')
    )
  }
  keys.reset()
  if (row.kind === 'time') writeLastEntry(session.me?.id ?? '', orgId, { project_id: row.project.id, work_type_id: row.workType.id })
  await loadWeek()
  return ''
}

async function savePrompt(value: string) {
  const current = editing.value
  const row = current && findRow(current.rowKey)
  if (!current?.prompt || !row || current.busy) return
  const description = value.trim()
  if (!description) {
    current.prompt.error = t('errors.required')
    return
  }
  current.busy = true
  const error = await create(row, current.day, current.prompt.value, description)
  current.busy = false
  if (!error) saved(current, current.move)
  else if (editing.value === current) current.prompt.error = error
  else showToast({ message: error })
}

const summary = computed(() => {
  const current = editing.value
  const row = current && findRow(current.rowKey)
  const date = current && week.value?.days[current.day]
  if (!current?.prompt || !row || !date) return ''
  return t('week.promptSummary', {
    quantity: quantityLabel(row.kind, current.prompt.value, locale.value),
    day: dayShort(date, locale.value),
    row: rowTitle(row),
  })
})

/** Keeps a row on screen after its last entry is gone. */
function remember(row: Row, stored: LocalRows) {
  if (row.kind === 'time') {
    const added = { project_id: row.project.id, work_type_id: row.workType.id, carried: false }
    if (!stored.time.some((r) => localTimeKey(r) === row.key)) stored.time.push(added)
  } else {
    const added = { project_id: row.project.id, origin: row.origin, destination: row.destination, return_trip: row.returnTrip, carried: false }
    if (!stored.mileage.some((r) => localMileageKey(r) === row.key)) stored.mileage.push(added)
  }
}

const removing = new Set<string>()
async function remove(row: Row, entry: WeekEntry, cell?: CellRef) {
  const stack = undoStack
  const orgId = org.value?.id
  const shown = week.value
  if (!orgId || !shown || removing.has(entry.id)) return
  const last = row.cells.flat().length === 1
  removing.add(entry.id)
  const result = await deleteEntry(orgId, entry.kind, entry.id, entry.version)
  removing.delete(entry.id)
  if (result.ok) {
    if (last && visit === visitOf(orgId, shown)) {
      remember(row, local)
      save()
    } else if (last && sameLogin()) {
      const stored = readLocalRows(shown.user.id, orgId, shown.start)
      remember(row, stored)
      writeLocalRows(shown.user.id, orgId, shown.start, stored)
    }
    const deletion: Deletion = { orgId, entry, version: result.data.version, cell, toastId: 0 }
    deletion.toastId = showToast({
      message: cell ? t('week.deletedUndo', { keys: undoKeys() }) : t('entries.deleted'),
      action: { label: t('entries.undo'), run: () => void undo(deletion) },
      timeoutMs: 10_000,
    })
    if (cell) stack.push(deletion)
  } else if (stale(result)) {
    staleToast(result)
  } else {
    showToast({ message: t('errors.generic') })
    return
  }
  await loadWeek()
}

async function undo(deletion: Deletion) {
  const stack = undoStack
  const at = stack.indexOf(deletion)
  if (at >= 0) stack.splice(at, 1)
  const { orgId, entry, version, cell, toastId } = deletion
  const result = await restoreEntry(orgId, entry.kind, entry.id, version)
  if (!result.ok) {
    showToast({ message: t('errors.generic') })
    // Back for another try, unless the week was left meanwhile.
    if (at >= 0) stack.push(deletion)
    return
  }
  dismissToast(toastId)
  await loadWeek()
  showToast({ message: t('entries.restored') })
  if (cell && stack === undoStack) await focusCell(cell.rowKey, cell.day)
}
function undoLast() {
  const last = undoStack.at(-1)
  if (last) void undo(last)
}
// The grid's cells report the shortcut themselves; a focused toast does not.
function undoFromToast(event: KeyboardEvent) {
  if (!isUndoKey(event) || !(event.target as Element).closest('.toast-region')) return
  event.preventDefault()
  undoLast()
}
onMounted(() => document.addEventListener('keydown', undoFromToast))
onBeforeUnmount(() => document.removeEventListener('keydown', undoFromToast))

async function clear(cell: CellRef) {
  const row = findRow(cell.rowKey)
  const [entry] = entriesAt(cell)
  if (!row || !entry) return
  // Only the grid has the shortcut; the day view keeps the toast's button.
  await remove(row, entry, wide.value ? { rowKey: cell.rowKey, day: cell.day } : undefined)
  void focusCell(cell.rowKey, cell.day)
}

// The list of a cell's entries.
const listRow = computed(() => (listCell.value ? findRow(listCell.value.rowKey) : undefined))
const listItems = computed(() => (listCell.value ? entriesAt(listCell.value) : []))
const listTitle = computed(() => {
  const date = listCell.value && week.value?.days[listCell.value.day]
  return date && listRow.value ? `${dayShort(date, locale.value)} · ${rowTitle(listRow.value)}` : ''
})
function openList(cell: CellRef) {
  listError.value = ''
  listCell.value = { ...cell }
}
function closeList() {
  const cell = listCell.value
  listCell.value = null
  if (cell) void focusCell(cell.rowKey, cell.day)
}
watch(
  () => listItems.value.length,
  (length) => {
    if (listCell.value && week.value && length === 0) closeList()
  },
)
async function addFromList(value: number, description: string, done: () => void) {
  const row = listRow.value
  const cell = listCell.value
  if (!row || !cell || adding.value) return
  adding.value = true
  listError.value = await create(row, cell.day, value, description)
  adding.value = false
  if (!listError.value) done()
}
function removeFromList(entry: WeekEntry) {
  if (listRow.value) void remove(listRow.value, entry)
}
function edited() {
  editingEntry.value = null
  void loadWeek()
}

// Rows without entries.
const visible = computed(() => [...rows.value.time, ...rows.value.mileage].map((r) => r.key))
const toCarry = computed(() => (week.value && writable.value ? carryable(week.value, rows.value) : noLocalRows()))
const carryCount = computed(() => toCarry.value.time.length + toCarry.value.mileage.length)

function carry() {
  local.time.push(...toCarry.value.time)
  local.mileage.push(...toCarry.value.mileage)
  save()
  show()
}

function added(key: string) {
  rowDialog.value = null
  save()
  show()
  void focusCell(key, Math.max(0, week.value?.days.indexOf(week.value.today) ?? 0))
}
function addTimeRow(row: LocalTimeRow) {
  local.time.push(row)
  added(localTimeKey(row))
}
function addMileageRow(row: LocalMileageRow) {
  local.mileage.push(row)
  added(localMileageKey(row))
}
function removeRow(rowKey: string) {
  local = { time: local.time.filter((r) => localTimeKey(r) !== rowKey), mileage: local.mileage.filter((r) => localMileageKey(r) !== rowKey) }
  save()
  show()
}
</script>

<template>
  <div
    v-if="org"
    class="week-page"
  >
    <div class="week-head">
      <h1>{{ t('week.title') }}</h1>
      <div
        v-if="shownStart"
        class="week-nav"
      >
        <button
          type="button"
          class="button button-secondary week-nav-arrow"
          data-testid="week-prev"
          :aria-label="t('week.previous')"
          :disabled="!canGoBack(shownStart)"
          @click="go(addDays(shownStart, -7))"
        >
          <svg
            class="week-icon"
            viewBox="0 0 16 16"
            aria-hidden="true"
          >
            <path d="M10 3 5 8l5 5" />
          </svg>
        </button>
        <p
          class="week-label"
          aria-live="polite"
        >
          <span class="week-number">{{ t('week.weekNumber', { n: isoWeek(shownStart) }) }}</span>
          <span class="week-range">{{ weekRangeLabel(shownStart, locale) }}</span>
        </p>
        <button
          type="button"
          class="button button-secondary week-nav-arrow"
          data-testid="week-next"
          :aria-label="t('week.next')"
          :disabled="!canGoForward(shownStart)"
          @click="go(addDays(shownStart, 7))"
        >
          <svg
            class="week-icon"
            viewBox="0 0 16 16"
            aria-hidden="true"
          >
            <path d="m6 3 5 5-5 5" />
          </svg>
        </button>
        <button
          type="button"
          class="button button-secondary"
          data-testid="week-this"
          @click="go('')"
        >
          {{ t('week.this') }}
        </button>
      </div>
      <label
        v-if="people.length"
        class="field week-person"
      >
        <span>{{ t('entries.person') }}</span>
        <select
          :value="personId"
          data-testid="week-person"
          @change="choosePerson"
        >
          <option
            v-for="person in people"
            :key="person.id"
            :value="person.id"
          >
            {{ person.label }}
          </option>
        </select>
      </label>
      <dl
        v-if="wide && week"
        class="week-stats"
      >
        <div>
          <dt>{{ t('week.hoursThisWeek') }}</dt>
          <dd data-testid="week-total-time">
            {{ formatDuration(week.totals.time_minutes) }}
          </dd>
        </div>
        <div>
          <dt>{{ t('week.kmThisWeek') }}</dt>
          <dd data-testid="week-total-km">
            {{ formatKilometers(week.totals.mileage_meters, locale) }}
          </dd>
        </div>
      </dl>
    </div>
    <p
      v-if="org.archived"
      class="muted week-notice"
    >
      {{ t('catalog.readOnlyArchivedOrg') }}
    </p>
    <p
      v-if="week?.user.disabled"
      class="muted week-notice"
    >
      {{ t('week.disabledUser', { name: week.user.display_name }) }}
    </p>

    <div
      v-if="optionsFailed || weekFailed"
      class="form-alert"
      role="alert"
    >
      <p>{{ t('catalog.loadError') }}</p>
      <button
        type="button"
        class="button button-secondary"
        data-testid="week-retry"
        @click="retry"
      >
        {{ t('entries.retry') }}
      </button>
    </div>
    <p
      v-else-if="!week || !options"
      class="muted"
    >
      {{ t('catalog.loading') }}
    </p>
    <template v-else>
      <component
        :is="wide ? WeekGrid : WeekDayView"
        ref="layout"
        :week="week"
        :rows="rows"
        :context="context"
        :editing="editing"
        :summary="summary"
        @activate="activate"
        @open="openCell"
        @begin="begin"
        @list="openList"
        @clear="clear"
        @text="(value: string) => editing && (editing.text = value)"
        @commit="commit"
        @cancel="cancel"
        @discard="discard"
        @blur="blurred"
        @save="savePrompt"
        @remove-row="removeRow"
        @undo="undoLast"
      >
        <template v-if="writable">
          <button
            type="button"
            class="button button-secondary"
            data-testid="week-add-time"
            @click="rowDialog = 'time'"
          >
            {{ t('week.addTimeRow') }}
          </button>
          <button
            type="button"
            class="button button-secondary"
            data-testid="week-add-mileage"
            @click="rowDialog = 'mileage'"
          >
            {{ t('week.addMileageRow') }}
          </button>
          <button
            v-if="carryCount"
            type="button"
            class="button button-secondary"
            data-testid="week-carry"
            @click="carry"
          >
            {{ t('week.carryOver', { n: carryCount }, carryCount) }}
          </button>
        </template>
      </component>

      <WeekCellDialog
        :open="listCell !== null"
        :title="listTitle"
        :kind="listRow?.kind ?? 'time'"
        :entries="listItems"
        :can-change="writable"
        :can-add="!!listRow && creatable(listRow, context)"
        :error="listError"
        :busy="adding"
        @close="closeList"
        @edit="(entry) => (editingEntry = entry)"
        @remove="removeFromList"
        @add="addFromList"
        @reset="listError = ''"
      />
      <EntryEditDialog
        :entry="editingEntry"
        :org="org"
        :options="options"
        :rules="rules"
        @close="editingEntry = null"
        @saved="edited"
        @stale="loadWeek"
      />
      <WeekRowDialog
        :kind="rowDialog"
        :options="options"
        :existing="visible"
        @close="rowDialog = null"
        @add-time="addTimeRow"
        @add-mileage="addMileageRow"
      />
    </template>
  </div>
  <NotFoundView v-else-if="!checking" />
</template>

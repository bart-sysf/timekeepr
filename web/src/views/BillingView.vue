<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import BillingActionBar from '@/components/BillingActionBar.vue'
import BillingDialog from '@/components/BillingDialog.vue'
import BillingGroups from '@/components/BillingGroups.vue'
import BillingTable from '@/components/BillingTable.vue'
import EntryFiltersBar from '@/components/EntryFilters.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import {
  billingApiQuery,
  billingExportUrl,
  billingFiltersFromQuery,
  billingFiltersToQuery,
  emptyBillingFilters,
  emptySelection,
  getBilling,
  getSelection,
  MAX_SELECTION,
  processItems,
  reopenItems,
  selectAll,
  selectedItems,
  selectedTotals,
  staleCounts,
  togglePage,
  toggleRow,
  type Billing,
  type BillingFilters,
  type BillingState,
  type Selection,
  type StaleReason,
  type Toggled,
} from '@/lib/billing'
import { listAll, type Customer, type Project, type WorkType } from '@/lib/catalog'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import {
  idempotencyKeys,
  listEntries,
  listMembers,
  MAX_EXPORT_ROWS,
  PAGE_SIZE,
  type Entry,
  type EntryFilters,
  type EntryList,
} from '@/lib/entries'
import { showsPerson, type EntryOptions } from '@/lib/entryOptions'
import { refreshOrganizations } from '@/lib/session'
import { showToast } from '@/lib/toast'
import NotFoundView from './NotFoundView.vue'

const STATES: BillingState[] = ['unprocessed', 'processed', 'billable']

const { t, n, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const { org, checking } = useCurrentOrg()
const heading = ref<HTMLElement>()

const filters = computed(() => billingFiltersFromQuery(route.query))
const badRange = computed(() => filters.value.date_from !== '' && filters.value.date_to !== '' && filters.value.date_from > filters.value.date_to)
/** What the entry filters component reads; it has no search, state or sort here. */
const entryFilters = computed<EntryFilters>(() => ({ ...filters.value, q: '', state: '', sort: 'date_asc' }))

function setFilters(patch: Partial<BillingFilters>, replace = false) {
  const next = { ...filters.value, offset: 0, ...patch }
  void router[replace ? 'replace' : 'push']({ query: billingFiltersToQuery(next) })
}
function onFilters(patch: Partial<EntryFilters>, replace?: boolean) {
  const own: Partial<EntryFilters> = { ...patch }
  delete own.q
  delete own.state
  delete own.sort
  setFilters(own as Partial<BillingFilters>, replace)
}
const clearFilters = () => setFilters(emptyBillingFilters(filters.value.state))

// Values the API would refuse leave the URL.
watch(
  () => route.query,
  (query) => {
    if (route.meta.titleKey !== 'billing.title') return
    const clean = billingFiltersToQuery(filters.value)
    const same = Object.keys(query).length === Object.keys(clean).length && Object.entries(clean).every(([key, value]) => query[key] === value)
    if (!same) void router.replace({ query: clean })
  },
  { immediate: true },
)

const options = ref<EntryOptions | null>(null)
const optionsFailed = ref(false)
const billing = ref<Billing | null>(null)
const billingFailed = ref(false)
const list = ref<EntryList | null>(null)
const listFailed = ref(false)
const listLoading = ref(false)
const failed = computed(() => optionsFailed.value || billingFailed.value || listFailed.value)

async function loadOptions() {
  const orgId = org.value?.id
  options.value = null
  optionsFailed.value = false
  if (!orgId) return
  const all = { status: 'all' }
  const [members, customers, projects, workTypes] = await Promise.all([
    listMembers(orgId),
    listAll<Customer>(orgId, 'customers', all),
    listAll<Project>(orgId, 'projects', all),
    listAll<WorkType>(orgId, 'work-types', all),
  ])
  if (org.value?.id !== orgId) return
  if (members.ok && customers.ok && projects.ok && workTypes.ok) {
    options.value = { members: members.data.items, customers: customers.data, projects: projects.data, workTypes: workTypes.data, routes: [] }
  } else {
    optionsFailed.value = true
  }
}

let latestBilling = 0
async function loadBilling() {
  const orgId = org.value?.id
  const request = ++latestBilling
  billingFailed.value = false
  if (!orgId || badRange.value) return
  const result = await getBilling(orgId, billingApiQuery(filters.value))
  if (request !== latestBilling) return
  billing.value = result.ok ? result.data : null
  billingFailed.value = !result.ok
}

let latestList = 0
async function loadList() {
  const orgId = org.value?.id
  const request = ++latestList
  listFailed.value = false
  listLoading.value = false
  if (!orgId || badRange.value) return
  listLoading.value = true
  const { offset } = filters.value
  const result = await listEntries(orgId, { ...billingApiQuery(filters.value), sort: 'date_asc', limit: PAGE_SIZE, offset })
  if (request !== latestList) return
  listLoading.value = false
  if (!result.ok) {
    list.value = null
    listFailed.value = true
    return
  }
  const { items, totals } = result.data
  // The page can fall off the end, for example after processing its entries.
  if (items.length === 0 && offset > 0) {
    setFilters({ offset: Math.max(0, Math.floor((totals.count - 1) / PAGE_SIZE) * PAGE_SIZE) }, true)
    return
  }
  list.value = result.data
}

const reload = () => Promise.all([loadBilling(), loadList()])
function retry() {
  if (optionsFailed.value) void loadOptions()
  if (billingFailed.value) void loadBilling()
  if (listFailed.value) void loadList()
}

// Selection. It lives with one organization and one set of filters.
const selection = shallowRef<Selection>(emptySelection())
const totals = computed(() => selectedTotals(selection.value))
const tooLarge = ref<number | null>(null)
const banner = ref<HTMLElement>()
const selectable = computed(() => !org.value?.archived && filters.value.state !== 'billable')
const everything = computed(() => selection.value.mode === 'all' && selection.value.excluded.size === 0)
const moreToSelect = computed(() => !everything.value && totals.value.count < (billing.value?.totals.count ?? 0))

function clearSelection() {
  selection.value = emptySelection()
  tooLarge.value = null
}
function apply({ sel, refused }: Toggled) {
  selection.value = sel
  tooLarge.value = refused ? MAX_SELECTION : null
}
const toggle = (entry: Entry) => apply(toggleRow(selection.value, entry))
const toggleAll = () => apply(togglePage(selection.value, list.value?.items ?? []))

const filterKey = computed(() => JSON.stringify([org.value?.id, billingApiQuery(filters.value)]))
let selecting = false
async function selectMatching() {
  const orgId = org.value?.id
  if (!orgId || selecting) return
  selecting = true
  const key = filterKey.value
  const query = billingApiQuery(filters.value)
  const [matching, fresh] = await Promise.all([getSelection(orgId, query), getBilling(orgId, query)])
  selecting = false
  if (key !== filterKey.value) return
  if (!matching.ok || !fresh.ok) {
    showToast({ message: t('errors.generic') })
    return
  }
  billing.value = fresh.data
  if (matching.data.too_large) {
    tooLarge.value = matching.data.limit
    return
  }
  selection.value = selectAll(selection.value, matching.data, fresh.data.totals)
  tooLarge.value = null
  // The link that was pressed is gone.
  await nextTick()
  if (document.activeElement === document.body) banner.value?.focus()
}

async function focusHeading() {
  await nextTick()
  heading.value?.focus()
}
async function clearFromBar() {
  clearSelection()
  await focusHeading()
}

// The confirmation dialog.
const confirming = ref(false)
const busy = ref(false)
const stale = ref<[StaleReason, number][] | null>(null)
const confirmFailed = ref(false)
const keys = idempotencyKeys()
const action = computed(() => (filters.value.state === 'processed' ? 'reopen' : 'process'))

function ask() {
  stale.value = null
  confirmFailed.value = false
  confirming.value = true
}

async function confirm() {
  const orgId = org.value?.id
  if (!orgId || busy.value) return
  const kind = action.value
  const items = selectedItems(selection.value)
  busy.value = true
  confirmFailed.value = false
  const send = kind === 'process' ? processItems : reopenItems
  const result = await send(orgId, items, keys.keyFor({ items }))
  busy.value = false
  if (org.value?.id !== orgId) return
  if (result.ok) {
    confirming.value = false
    const { count } = result.data
    showToast({ message: t(kind === 'process' ? 'billing.processedToast' : 'billing.reopenedToast', { n: n(count, 'decimal') }, count) })
    clearSelection()
    keys.reset()
    void reload()
    await focusHeading()
  } else if (result.code === 'selection_stale') {
    stale.value = staleCounts(result.items ?? [])
  } else if (result.kind === 'archived') {
    confirming.value = false
    showToast({ message: t('errors.orgArchived') })
    await refreshOrganizations()
    clearSelection()
    await focusHeading()
  } else {
    confirmFailed.value = true
    showToast({ message: t('errors.generic') })
  }
}

async function reloadStale() {
  confirming.value = false
  clearSelection()
  void reload()
  await focusHeading()
}

watch(
  () => org.value?.id,
  () => void loadOptions(),
  { immediate: true },
)
watch(
  filterKey,
  () => {
    clearSelection()
    confirming.value = false
    billing.value = null
    list.value = null
    void loadBilling()
  },
  { immediate: true },
)
watch([filterKey, () => filters.value.offset], () => void loadList(), { immediate: true })

async function filterProject(id: string) {
  setFilters({ project_id: id })
  // The link goes away with the old groups.
  await focusHeading()
}

const rangeText = computed(() => {
  const page = list.value
  if (!page) return ''
  const from = filters.value.offset + 1
  return t('entries.range', { from: n(from, 'decimal'), to: n(from + page.items.length - 1, 'decimal'), count: n(page.totals.count, 'decimal') })
})
</script>

<template>
  <div
    v-if="org"
    class="billing-page"
  >
    <div class="billing-head">
      <h1
        ref="heading"
        tabindex="-1"
      >
        {{ t('billing.title') }}
      </h1>
      <fieldset
        class="segmented billing-status"
        data-testid="billing-status"
      >
        <legend class="sr-only">
          {{ t('billing.status') }}
        </legend>
        <div class="segmented-options">
          <template
            v-for="state in STATES"
            :key="state"
          >
            <input
              :id="`billing-status-${state}`"
              type="radio"
              name="billing-status"
              :value="state"
              :checked="filters.state === state"
              :data-testid="`billing-status-${state}`"
              @change="setFilters({ state })"
            >
            <label :for="`billing-status-${state}`">{{ t(`billing.state.${state}`) }}</label>
          </template>
        </div>
      </fieldset>
    </div>
    <p
      v-if="org.archived"
      class="muted"
    >
      {{ t('catalog.readOnlyArchivedOrg') }}
    </p>
    <section
      v-if="options"
      class="wide billing-filters"
    >
      <EntryFiltersBar
        :key="org.id"
        :filters="entryFilters"
        :options="options"
        hide-search
        hide-state
        @change="onFilters"
        @clear="clearFilters"
      />
    </section>
    <div
      v-if="failed"
      class="form-alert"
      role="alert"
    >
      <p>{{ t('catalog.loadError') }}</p>
      <button
        type="button"
        class="button button-secondary"
        data-testid="billing-retry"
        @click="retry"
      >
        {{ t('entries.retry') }}
      </button>
    </div>
    <p
      v-else-if="!options || (!badRange && (!billing || !list))"
      class="muted"
    >
      {{ t('catalog.loading') }}
    </p>
    <template v-else-if="!badRange && billing && list">
      <section
        class="wide billing-summary"
        :aria-label="t('billing.totalsRegion')"
        data-testid="billing-totals"
      >
        <dl>
          <dt>{{ t(`billing.hours.${filters.state}`) }}</dt>
          <dd>{{ formatDuration(billing.totals.time_minutes) }}</dd>
        </dl>
        <dl>
          <dt>{{ t(`billing.km.${filters.state}`) }}</dt>
          <dd>{{ formatKilometers(billing.totals.mileage_meters, locale) }}</dd>
        </dl>
        <dl>
          <dt>{{ t('billing.entries') }}</dt>
          <dd>{{ n(billing.totals.count, 'decimal') }}</dd>
        </dl>
        <p
          v-if="billing.totals.count > MAX_EXPORT_ROWS"
          class="muted billing-export"
        >
          {{ t('entries.exportTooLarge') }}
        </p>
        <a
          v-else
          class="billing-export"
          :href="billingExportUrl(org.id, filters)"
          download
          data-testid="billing-export"
        >{{ t('billing.export') }}</a>
      </section>
      <p
        v-if="billing.totals.count === 0"
        class="muted empty"
        data-testid="billing-empty"
      >
        {{ t('billing.empty') }}
      </p>
      <template v-else>
        <section class="wide billing-panel">
          <BillingGroups
            :groups="billing.groups"
            :totals="billing.totals"
            @project="filterProject"
          />
        </section>
        <section
          class="wide billing-panel"
          :aria-label="t('billing.entriesRegion')"
        >
          <p
            v-if="selectable && totals.count > 0"
            ref="banner"
            class="billing-banner"
            tabindex="-1"
          >
            <template v-if="everything">
              <span>{{ t('billing.allSelected', { total: n(totals.count, 'decimal') }) }}</span>
              <button
                type="button"
                class="link-button"
                @click="clearFromBar"
              >
                {{ t('billing.clear') }}
              </button>
            </template>
            <template v-else>
              <span>{{ t('billing.selectedOf', { n: n(totals.count, 'decimal'), total: n(billing.totals.count, 'decimal') }) }}</span>
              <button
                v-if="moreToSelect"
                type="button"
                class="link-button"
                data-testid="billing-select-all"
                @click="selectMatching"
              >
                {{ t('billing.selectAll', { total: n(billing.totals.count, 'decimal') }) }}
              </button>
            </template>
          </p>
          <p
            v-if="tooLarge !== null"
            class="form-alert billing-too-large"
            role="alert"
            data-testid="billing-too-large"
          >
            {{ t('billing.tooLarge', { limit: n(tooLarge, 'decimal') }) }}
          </p>
          <button
            v-if="selectable"
            type="button"
            class="link-button billing-select-page"
            data-testid="billing-select-page"
            @click="toggleAll"
          >
            {{ t('billing.selectPage') }}
          </button>
          <p
            v-if="listLoading"
            class="muted billing-loading"
          >
            {{ t('catalog.loading') }}
          </p>
          <BillingTable
            :entries="list.items"
            :selection="selection"
            :selectable="selectable"
            :show-person="showsPerson(options.members)"
            @toggle="toggle"
            @toggle-page="toggleAll"
          />
          <nav
            class="entry-paging billing-paging"
            :aria-label="t('entries.pages')"
          >
            <button
              type="button"
              class="button button-secondary"
              data-testid="previous"
              :disabled="filters.offset === 0"
              @click="setFilters({ offset: Math.max(0, filters.offset - PAGE_SIZE) })"
            >
              {{ t('entries.previous') }}
            </button>
            <p data-testid="range">
              {{ rangeText }}
            </p>
            <button
              type="button"
              class="button button-secondary"
              data-testid="next"
              :disabled="list.next_offset === null"
              @click="setFilters({ offset: list.next_offset ?? 0 })"
            >
              {{ t('entries.next') }}
            </button>
          </nav>
        </section>
      </template>
    </template>
    <BillingActionBar
      v-if="selectable && totals.count > 0"
      :state="filters.state"
      :count="totals.count"
      :minutes="totals.minutes"
      :meters="totals.meters"
      @clear="clearFromBar"
      @act="ask"
    />
    <BillingDialog
      :open="confirming"
      :action="action"
      :count="totals.count"
      :minutes="totals.minutes"
      :meters="totals.meters"
      :busy="busy"
      :stale="stale"
      :alert="confirmFailed ? t('errors.generic') : ''"
      @close="confirming = false"
      @confirm="confirm"
      @reload="reloadStale"
    />
  </div>
  <NotFoundView v-else-if="!checking" />
</template>

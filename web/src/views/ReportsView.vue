<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import EntryFiltersBar from '@/components/EntryFilters.vue'
import ReportPeriod from '@/components/ReportPeriod.vue'
import ReportTargets, { type Scope } from '@/components/ReportTargets.vue'
import ReportTotals from '@/components/ReportTotals.vue'
import ReportTrips from '@/components/ReportTrips.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import { useWide } from '@/composables/useWide'
import { listAll, type Customer, type Project, type WorkType } from '@/lib/catalog'
import { emptyFilters, listMembers, type EntryFilters, type Member } from '@/lib/entries'
import { memberOption, type EntryOptions } from '@/lib/entryOptions'
import { todayIn } from '@/lib/entryForm'
import {
  breakdownExportUrl,
  breakdownQuery,
  getBreakdown,
  getTripLog,
  GROUPS,
  listTargets,
  periodRange,
  reportStateFromQuery,
  reportStateToQuery,
  tabQuery,
  tripLogExportUrl,
  tripLogQuery,
  VIEWS,
  type Breakdown,
  type GroupBy,
  type ReportState,
  type Target,
  type TripLog,
} from '@/lib/reports'
import NotFoundView from './NotFoundView.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const wide = useWide()
const { org, checking } = useCurrentOrg()

/** The query is only this page's while its route is current. */
const here = computed(() => route.meta.titleKey === 'reports.title')
const today = computed(() => todayIn(org.value?.timezone ?? 'UTC'))
const state = computed(() => reportStateFromQuery(route.query, today.value))
const range = computed(() => periodRange(state.value, today.value))

function setState(patch: Partial<ReportState>) {
  void router.push({ query: reportStateToQuery({ ...state.value, ...patch }, today.value) })
}

// Values the page would refuse leave the URL.
watch(
  [() => route.query, () => org.value?.id],
  ([query, orgId]) => {
    if (!here.value || !orgId) return
    const clean = reportStateToQuery(state.value, today.value)
    const same = Object.keys(query).length === Object.keys(clean).length && Object.entries(clean).every(([key, value]) => query[key] === value)
    if (!same) void router.replace({ query: clean })
  },
  { immediate: true },
)

// Members and the catalog belong to the organization, not to a query.
const members = ref<Member[] | null>(null)
const membersFailed = ref(false)
const catalog = ref<Pick<EntryOptions, 'customers' | 'projects' | 'workTypes'> | null>(null)
const catalogFailed = ref(false)

async function loadMembers() {
  const orgId = org.value?.id
  membersFailed.value = false
  if (!orgId) return
  const result = await listMembers(orgId, true)
  if (org.value?.id !== orgId) return
  if (result.ok) members.value = result.data.items
  else membersFailed.value = true
}

async function loadCatalog() {
  const orgId = org.value?.id
  catalogFailed.value = false
  if (!orgId) return
  const all = { status: 'all' }
  const [customers, projects, workTypes] = await Promise.all([
    listAll<Customer>(orgId, 'customers', all),
    listAll<Project>(orgId, 'projects', all),
    listAll<WorkType>(orgId, 'work-types', all),
  ])
  if (org.value?.id !== orgId) return
  if (customers.ok && projects.ok && workTypes.ok) catalog.value = { customers: customers.data, projects: projects.data, workTypes: workTypes.data }
  else catalogFailed.value = true
}

watch(
  () => org.value?.id,
  () => {
    members.value = null
    catalog.value = null
    void loadMembers()
    void loadCatalog()
  },
  { immediate: true },
)

const options = computed<EntryOptions | null>(() => (members.value && catalog.value ? { members: members.value, ...catalog.value, routes: [] } : null))

// One report per tab. Its key names what it shows; an empty key means nothing to ask.
const keyFor = (view: ReportState['view'], query: () => object | null) =>
  computed(() => {
    const orgId = org.value?.id
    if (!here.value || !orgId || state.value.view !== view) return ''
    const asked = query()
    return asked ? JSON.stringify([orgId, asked]) : ''
  })

const totalsQuery = computed(() => (range.value.ok ? breakdownQuery(state.value, range.value) : null))
const logQuery = computed(() => (range.value.ok ? tripLogQuery(state.value, range.value) : null))

const breakdown = ref<Breakdown | null>(null)
const breakdownFailed = ref(false)
const breakdownKey = keyFor('totals', () => totalsQuery.value)
let latestBreakdown = 0
async function loadBreakdown() {
  const request = ++latestBreakdown
  breakdownFailed.value = false
  if (!breakdownKey.value) return
  const result = await getBreakdown(org.value!.id, totalsQuery.value!)
  if (request !== latestBreakdown) return
  breakdown.value = result.ok ? result.data : null
  breakdownFailed.value = !result.ok
}

const trips = ref<TripLog | null>(null)
const tripsFailed = ref(false)
const tripsTooLarge = ref(false)
const tripsKey = keyFor('trips', () => logQuery.value)
let latestTrips = 0
async function loadTrips() {
  const request = ++latestTrips
  tripsFailed.value = false
  tripsTooLarge.value = false
  if (!tripsKey.value) return
  const result = await getTripLog(org.value!.id, logQuery.value!)
  if (request !== latestTrips) return
  trips.value = result.ok ? result.data : null
  tripsTooLarge.value = !result.ok && result.code === 'export_too_large'
  tripsFailed.value = !result.ok && !tripsTooLarge.value
}

const targets = ref<Target[] | null>(null)
const targetsFailed = ref(false)
const targetsKey = keyFor('targets', () => ({ year: state.value.year }))
let latestTargets = 0
async function loadTargets() {
  const request = ++latestTargets
  targetsFailed.value = false
  if (!targetsKey.value) return
  const result = await listTargets(org.value!.id, { year: state.value.year })
  if (request !== latestTargets) return
  targets.value = result.ok ? result.data.items : null
  targetsFailed.value = !result.ok
}

watch(breakdownKey, () => ((breakdown.value = null), void loadBreakdown()), { immediate: true })
watch(tripsKey, () => ((trips.value = null), void loadTrips()), { immediate: true })
watch(targetsKey, () => ((targets.value = null), void loadTargets()), { immediate: true })

function onTarget(scope: Scope, userId: string, target: Target | null) {
  if (scope.orgId !== org.value?.id || scope.year !== state.value.year || !targets.value) return
  targets.value = [...targets.value.filter((item) => item.user.id !== userId), ...(target ? [target] : [])]
}

const failed = computed(() => {
  switch (state.value.view) {
    case 'totals':
      return membersFailed.value || catalogFailed.value || breakdownFailed.value
    case 'trips':
      return membersFailed.value || tripsFailed.value
    default:
      return membersFailed.value || targetsFailed.value
  }
})
const loading = computed(() => {
  if (state.value.view === 'targets') return !members.value || !targets.value
  if (!range.value.ok) return false
  if (state.value.view === 'totals') return !options.value || !breakdown.value
  return !members.value || (!trips.value && !tripsTooLarge.value)
})
function retry() {
  if (membersFailed.value) void loadMembers()
  if (catalogFailed.value) void loadCatalog()
  if (breakdownFailed.value) void loadBreakdown()
  if (tripsFailed.value) void loadTrips()
  if (targetsFailed.value) void loadTargets()
}

/** What the entry filters component reads; the period is picked in the header. */
const entryFilters = computed<EntryFilters>(() => {
  const { customer_id, project_id, work_type_id, kind, state: entryState, user_id } = state.value
  return { ...emptyFilters(), customer_id, project_id, work_type_id, kind, state: entryState, user_id }
})
function onFilters(patch: Partial<EntryFilters>) {
  const own: Partial<EntryFilters> = { ...patch }
  delete own.q
  delete own.sort
  delete own.date_from
  delete own.date_to
  delete own.offset
  setState(own as Partial<ReportState>)
}
const clearFilters = () => setState({ customer_id: '', project_id: '', work_type_id: '', kind: '', state: '', user_id: '' })

const timeOnly = computed(() => state.value.group === 'work_type' || state.value.work_type_id !== '')
</script>

<template>
  <div
    v-if="org"
    class="reports-page"
  >
    <div class="report-head">
      <h1>{{ t('reports.title') }}</h1>
      <ReportPeriod
        v-if="state.view !== 'targets'"
        :period="state.period"
        :date-from="state.date_from"
        :date-to="state.date_to"
        :range="range"
        @change="setState"
      />
    </div>
    <nav
      class="report-tabs"
      :aria-label="t('reports.views')"
      data-testid="reports-tabs"
    >
      <!-- Router links ignore the query, which is all that tells these apart. -->
      <RouterLink
        v-for="view in VIEWS"
        :key="view"
        v-slot="{ href, navigate }"
        :to="{ path: `/o/${org.slug}/reports`, query: tabQuery(state, view, today) }"
        custom
      >
        <a
          :href="href"
          :aria-current="state.view === view ? 'page' : undefined"
          @click="navigate"
        >{{ t(`reports.view.${view}`) }}</a>
      </RouterLink>
    </nav>

    <template v-if="state.view === 'totals'">
      <div class="report-toolbar">
        <fieldset
          v-if="wide"
          class="segmented"
          data-testid="reports-group"
        >
          <legend>{{ t('reports.groupBy') }}</legend>
          <div class="segmented-options">
            <template
              v-for="group in GROUPS"
              :key="group"
            >
              <input
                :id="`reports-group-${group}`"
                type="radio"
                name="reports-group"
                :value="group"
                :checked="state.group === group"
                @change="setState({ group })"
              >
              <label :for="`reports-group-${group}`">{{ t(`reports.group.${group}`) }}</label>
            </template>
          </div>
        </fieldset>
        <div
          v-else
          class="field"
        >
          <label for="reports-group-select">{{ t('reports.groupBy') }}</label>
          <select
            id="reports-group-select"
            :value="state.group"
            data-testid="reports-group-select"
            @change="setState({ group: ($event.target as HTMLSelectElement).value as GroupBy })"
          >
            <option
              v-for="group in GROUPS"
              :key="group"
              :value="group"
            >
              {{ t(`reports.group.${group}`) }}
            </option>
          </select>
        </div>
        <a
          v-if="totalsQuery"
          class="report-export"
          :href="breakdownExportUrl(org.id, totalsQuery)"
          download
          data-testid="reports-export"
        >{{ t('reports.export') }}</a>
      </div>
      <section
        v-if="options"
        class="report-panel report-filters"
      >
        <EntryFiltersBar
          :key="org.id"
          :filters="entryFilters"
          :options="options"
          hide-search
          hide-dates
          @change="onFilters"
          @clear="clearFilters"
        />
      </section>
      <p
        v-if="timeOnly"
        class="muted"
        data-testid="reports-time-only"
      >
        {{ t('reports.timeOnly') }}
      </p>
    </template>

    <div
      v-else-if="state.view === 'trips'"
      class="report-toolbar"
    >
      <div
        v-if="members && members.length > 1"
        class="field"
      >
        <label for="reports-person">{{ t('entries.person') }}</label>
        <select
          id="reports-person"
          :value="state.user_id"
          data-testid="reports-person"
          @change="setState({ user_id: ($event.target as HTMLSelectElement).value })"
        >
          <option value="">
            {{ t('reports.trips.everyone') }}
          </option>
          <option
            v-for="member in members"
            :key="member.id"
            :value="member.id"
          >
            {{ memberOption(member, t) }}
          </option>
        </select>
      </div>
      <p class="muted report-note">
        {{ t('reports.trips.note') }}
      </p>
      <a
        v-if="logQuery && !tripsTooLarge"
        class="report-export"
        :href="tripLogExportUrl(org.id, logQuery)"
        download
        data-testid="reports-export"
      >{{ t('reports.export') }}</a>
    </div>

    <template v-else>
      <p
        v-if="org.archived"
        class="muted"
      >
        {{ t('catalog.readOnlyArchivedOrg') }}
      </p>
      <ReportTargets
        :org-id="org.id"
        :year="state.year"
        :members="failed ? null : members"
        :items="targets"
        :archived="org.archived"
        @year="(year) => setState({ year })"
        @changed="onTarget"
        @reload="loadTargets"
      />
    </template>

    <div
      v-if="failed"
      class="form-alert"
      role="alert"
    >
      <p>{{ t('catalog.loadError') }}</p>
      <button
        type="button"
        class="button button-secondary"
        data-testid="reports-retry"
        @click="retry"
      >
        {{ t('entries.retry') }}
      </button>
    </div>
    <p
      v-else-if="loading"
      class="muted"
    >
      {{ t('catalog.loading') }}
    </p>
    <ReportTotals
      v-else-if="state.view === 'totals' && range.ok && breakdown"
      :report="breakdown"
    />
    <template v-else-if="state.view === 'trips' && range.ok">
      <p
        v-if="tripsTooLarge"
        class="muted"
      >
        {{ t('entries.exportTooLarge') }}
      </p>
      <ReportTrips
        v-else-if="trips && members"
        :log="trips"
        :members="members"
        :show-driver="!state.user_id && members.length > 1"
      />
    </template>
  </div>
  <NotFoundView v-else-if="!checking" />
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type { EntryAction } from '@/components/EntryActions.vue'
import EntryEditDialog from '@/components/EntryEditDialog.vue'
import EntryFiltersBar from '@/components/EntryFilters.vue'
import EntryHistoryDialog from '@/components/EntryHistoryDialog.vue'
import EntryTable from '@/components/EntryTable.vue'
import QuickEntryPanel from '@/components/QuickEntryPanel.vue'
import RecordDialog from '@/components/RecordDialog.vue'
import RouteDialog from '@/components/RouteDialog.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import { useFormState } from '@/composables/useFormState'
import { useWorkTypeRules } from '@/composables/useWorkTypeRules'
import { listAll, type Customer, type Project, type Route, type WorkType } from '@/lib/catalog'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import {
  activeFilters,
  deleteEntry,
  emptyFilters,
  exportUrl,
  filtersFromQuery,
  filtersToQuery,
  listEntries,
  listMembers,
  MAX_EXPORT_ROWS,
  PAGE_SIZE,
  restoreEntry,
  type Entry,
  type EntryFilters,
  type EntryList,
} from '@/lib/entries'
import { showsPerson, type EntryOptions } from '@/lib/entryOptions'
import { formatDate } from '@/lib/formatDate'
import { showToast } from '@/lib/toast'
import NotFoundView from './NotFoundView.vue'

const { t, n, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const { org, checking } = useCurrentOrg()
const rules = useWorkTypeRules()

const options = ref<EntryOptions | null>(null)
const optionsFailed = ref(false)
const list = ref<EntryList | null>(null)
const listFailed = ref(false)

const filters = computed(() => filtersFromQuery(route.query))
const badRange = computed(() => filters.value.date_from !== '' && filters.value.date_to !== '' && filters.value.date_from > filters.value.date_to)
const showPerson = computed(() => showsPerson(options.value?.members ?? []))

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
  } else {
    optionsFailed.value = true
  }
}

let latest = 0
async function loadList() {
  const orgId = org.value?.id
  const request = ++latest
  listFailed.value = false
  if (!orgId || badRange.value) {
    list.value = null
    return
  }
  const result = await listEntries(orgId, { ...filtersToQuery(filters.value), limit: PAGE_SIZE })
  if (request !== latest) return
  if (!result.ok) {
    list.value = null
    listFailed.value = true
    return
  }
  const { items, totals } = result.data
  // The page can fall off the end, for example after deleting its only entry.
  if (items.length === 0 && totals.count > 0 && filters.value.offset > 0) {
    setFilters({ offset: Math.floor((totals.count - 1) / PAGE_SIZE) * PAGE_SIZE }, true)
    return
  }
  list.value = result.data
}

const editing = ref<Entry | null>(null)
const showing = ref<Entry | null>(null)
const deleting = ref<Entry | null>(null)
const routing = ref<Entry | null>(null)
const deletion = useFormState()
const panel = ref<InstanceType<typeof QuickEntryPanel>>()

watch(
  () => org.value?.id,
  () => {
    editing.value = showing.value = deleting.value = routing.value = null
    list.value = null
    void loadOptions()
  },
  { immediate: true },
)
watch([() => org.value?.id, () => JSON.stringify(filtersToQuery(filters.value))], loadList, { immediate: true })

function setFilters(patch: Partial<EntryFilters>, replace = false) {
  const next = { ...filters.value, offset: 0, ...patch }
  void router[replace ? 'replace' : 'push']({ query: filtersToQuery(next) })
}
const clearFilters = () => setFilters({ ...emptyFilters(), sort: filters.value.sort })
const toggleSort = () => setFilters({ sort: filters.value.sort === 'date_desc' ? 'date_asc' : 'date_desc' })

function act(action: EntryAction, entry: Entry) {
  if (action === 'edit') editing.value = entry
  else if (action === 'duplicate') panel.value?.prefill(entry)
  else if (action === 'history') showing.value = entry
  else if (action === 'route') routing.value = entry
  else {
    deletion.reset()
    deleting.value = entry
  }
}

function edited() {
  editing.value = null
  void loadList()
}

async function confirmDelete() {
  const entry = deleting.value
  const orgId = org.value?.id
  if (!entry || !orgId || deletion.busy.value) return
  deletion.reset()
  deletion.busy.value = true
  const result = await deleteEntry(orgId, entry.kind, entry.id, entry.version)
  deletion.busy.value = false
  if (result.ok) {
    deleting.value = null
    const { version } = result.data
    showToast({ message: t('entries.deleted'), action: { label: t('entries.undo'), run: () => void undo(orgId, entry, version) }, timeoutMs: 10_000 })
    void loadList()
  } else if (result.kind === 'conflict') {
    deleting.value = null
    showToast({ message: t('errors.versionConflict') })
    void loadList()
  } else {
    deletion.failAction(result)
  }
}

async function undo(orgId: string, entry: Entry, version: number) {
  const result = await restoreEntry(orgId, entry.kind, entry.id, version)
  showToast({ message: result.ok ? t('entries.restored') : t('errors.generic') })
  if (result.ok) void loadList()
}

const deletingText = computed(() => {
  const entry = deleting.value
  if (!entry) return null
  return {
    date: formatDate(entry.work_date, locale.value),
    quantity: entry.kind === 'time' ? formatDuration(entry.duration_minutes) : t('routes.km', { value: formatKilometers(entry.distance_meters, locale.value) }),
    text: entry.kind === 'time' ? entry.description : entry.purpose,
  }
})

const activeProjects = computed(() => options.value?.projects.filter((p) => !p.archived) ?? [])
const routePrefill = computed(() => {
  const entry = routing.value
  if (!entry || entry.kind !== 'mileage') return undefined
  const meters = entry.distance_meters
  return {
    name: [...`${entry.origin} – ${entry.destination}`].slice(0, 100).join(''),
    origin: entry.origin,
    destination: entry.destination,
    distance_meters: !entry.return_trip ? meters : meters % 2 === 0 ? meters / 2 : null,
    default_project_id: activeProjects.value.some((p) => p.id === entry.project.id) ? entry.project.id : null,
  }
})
function routeSaved(saved: Route) {
  routing.value = null
  options.value?.routes.push(saved)
  showToast({ message: t('entries.routeSaved') })
}

const totalsText = computed(() => {
  const totals = list.value?.totals
  if (!totals) return ''
  return t(
    'entries.totals',
    { count: n(totals.count, 'decimal'), hours: formatDuration(totals.time_minutes), km: formatKilometers(totals.mileage_meters, locale.value) },
    totals.count,
  )
})
const rangeText = computed(() => {
  const page = list.value
  if (!page) return ''
  const from = filters.value.offset + 1
  return t('entries.range', { from: n(from, 'decimal'), to: n(from + page.items.length - 1, 'decimal'), count: n(page.totals.count, 'decimal') })
})
const emptyText = computed(() => {
  if (activeFilters(filters.value) > 0) return t('entries.emptyFiltered')
  return org.value?.archived ? t('entries.emptyArchived') : t('entries.empty')
})
</script>

<template>
  <div
    v-if="org"
    class="entries-page"
  >
    <h1>{{ t('entries.title') }}</h1>
    <p
      v-if="org.archived"
      class="muted"
    >
      {{ t('catalog.readOnlyArchivedOrg') }}
    </p>
    <div
      v-if="optionsFailed"
      class="form-alert"
      role="alert"
    >
      <p>{{ t('catalog.loadError') }}</p>
      <button
        type="button"
        class="button button-secondary"
        data-testid="retry-options"
        @click="loadOptions"
      >
        {{ t('entries.retry') }}
      </button>
    </div>
    <p
      v-else-if="!options"
      class="muted"
    >
      {{ t('catalog.loading') }}
    </p>
    <template v-else>
      <QuickEntryPanel
        v-if="!org.archived"
        :key="org.id"
        ref="panel"
        :org="org"
        :options="options"
        :rules="rules"
        @saved="loadList"
      />
      <section class="wide entry-list">
        <EntryFiltersBar
          :key="org.id"
          :filters="filters"
          :options="options"
          @change="setFilters"
          @clear="clearFilters"
        />
        <div
          v-if="list"
          class="entry-summary"
        >
          <p data-testid="totals">
            {{ totalsText }}
          </p>
          <p
            v-if="list.totals.count > MAX_EXPORT_ROWS"
            class="muted"
            data-testid="export-too-large"
          >
            {{ t('entries.exportTooLarge') }}
          </p>
          <a
            v-else
            :href="exportUrl(org.id, filters)"
            download
            data-testid="export"
          >{{ t('entries.export') }}</a>
        </div>
        <div
          v-if="listFailed"
          class="form-alert"
          role="alert"
          data-testid="list-error"
        >
          <p>{{ t('catalog.loadError') }}</p>
          <button
            type="button"
            class="button button-secondary"
            data-testid="retry-list"
            @click="loadList"
          >
            {{ t('entries.retry') }}
          </button>
        </div>
        <template v-else-if="list">
          <p
            v-if="list.items.length === 0"
            class="muted empty"
            data-testid="entries-empty"
          >
            {{ emptyText }}
          </p>
          <template v-else>
            <EntryTable
              :entries="list.items"
              :sort="filters.sort"
              :show-person="showPerson"
              :read-only="org.archived"
              @sort="toggleSort"
              @act="act"
            />
            <nav
              class="entry-paging"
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
          </template>
        </template>
        <p
          v-else-if="!badRange"
          class="muted"
        >
          {{ t('catalog.loading') }}
        </p>
      </section>

      <EntryEditDialog
        :entry="editing"
        :org="org"
        :options="options"
        :rules="rules"
        @close="editing = null"
        @saved="edited"
        @stale="loadList"
      />
      <EntryHistoryDialog
        :entry="showing"
        :org="org"
        :options="options"
        @close="showing = null"
      />
      <RecordDialog
        :open="deleting !== null"
        :title="t('entries.deleteConfirm')"
        :submit-label="t('entries.delete')"
        :busy="deletion.busy.value"
        :alert="deletion.alertMessage.value"
        @close="deleting = null"
        @submit="confirmDelete"
      >
        <dl
          v-if="deletingText"
          class="facts"
          data-testid="delete-facts"
        >
          <dt>{{ t('entries.date') }}</dt>
          <dd>{{ deletingText.date }}</dd>
          <dt>{{ t('entries.quantity') }}</dt>
          <dd>{{ deletingText.quantity }}</dd>
          <dt>{{ t('entries.descriptionOrPurpose') }}</dt>
          <dd>{{ deletingText.text }}</dd>
        </dl>
      </RecordDialog>
      <RouteDialog
        :open="routing !== null"
        :org="org"
        :projects="activeProjects"
        :prefill="routePrefill"
        @close="routing = null"
        @saved="routeSaved"
      />
    </template>
  </div>
  <NotFoundView v-else-if="!checking" />
</template>

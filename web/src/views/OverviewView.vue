<script setup lang="ts">
import { computed, ref, shallowRef, useId, watch, type Ref, type ShallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import TargetBar from '@/components/TargetBar.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import type { Outcome } from '@/lib/catalog'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import { journeyText, listEntries, type Entry, type EntryList } from '@/lib/entries'
import { todayIn } from '@/lib/entryForm'
import { formatDate } from '@/lib/formatDate'
import {
  formatPercent,
  getOutstanding,
  getSummary,
  listTargets,
  monthLabel,
  periodRange,
  utilizationBp,
  type Outstanding,
  type Summary,
  type Targets,
} from '@/lib/reports'
import { session } from '@/lib/session'
import NotFoundView from './NotFoundView.vue'

const { t, locale } = useI18n()
const { org, checking } = useCurrentOrg()
const uid = useId()

const today = computed(() => todayIn(org.value?.timezone ?? 'UTC'))
const year = computed(() => Number(today.value.slice(0, 4)))
const me = computed(() => session.me?.id ?? '')

const between = (period: 'this_month' | 'this_year'): Record<string, string> => {
  const range = periodRange({ period, date_from: '', date_to: '' }, today.value)
  return range.ok ? { date_from: range.from, date_to: range.to, user_id: me.value } : { user_id: me.value }
}

/** One of the page's requests, so that Retry repeats only what failed. */
function request<T>(send: (orgId: string) => Promise<Outcome<T>>) {
  const data = shallowRef<T | null>(null) as ShallowRef<T | null>
  const failed: Ref<boolean> = ref(false)
  let latest = 0
  async function load() {
    const orgId = org.value?.id
    const asked = ++latest
    failed.value = false
    if (!orgId) return
    const result = await send(orgId)
    if (asked !== latest) return
    data.value = result.ok ? result.data : null
    failed.value = !result.ok
  }
  return { data, failed, load }
}

const month = request<Summary>((orgId) => getSummary(orgId, between('this_month')))
const whole = request<Summary>((orgId) => getSummary(orgId, between('this_year')))
const outstanding = request<Outstanding>(getOutstanding)
const targets = request<Targets>((orgId) => listTargets(orgId, { year: year.value, user_id: me.value }))
const recent = request<EntryList>((orgId) => listEntries(orgId, { user_id: me.value, limit: 5 }))
const requests = [month, whole, outstanding, targets, recent]

watch(
  () => org.value?.id,
  () => {
    for (const each of requests) {
      each.data.value = null
      void each.load()
    }
  },
  { immediate: true },
)

const failed = computed(() => requests.some((each) => each.failed.value))
function retry() {
  for (const each of requests) if (each.failed.value) void each.load()
}

const view = computed(() => {
  const [m, y, o, g, r] = [month.data.value, whole.data.value, outstanding.data.value, targets.data.value, recent.data.value]
  return m && y && o && g && r ? { month: m, year: y, outstanding: o, target: g.items[0], entries: r.items } : null
})

const work = computed(() => {
  if (!view.value) return []
  const both = [view.value.month, view.value.year]
  const percent = (bp: number | null) => (bp === null ? '–' : formatPercent(bp, locale.value))
  return [
    { label: 'reports.hours', cells: both.map((s) => formatDuration(s.time.total_minutes)) },
    { label: 'reports.billable', cells: both.map((s) => formatDuration(s.time.billable_minutes)) },
    { label: 'reports.utilization', cells: both.map((s) => percent(utilizationBp(s.time.billable_minutes, s.time.total_minutes))) },
    { label: 'reports.km', cells: both.map((s) => formatKilometers(s.mileage.total_meters, locale.value)) },
  ]
})

const describe = (entry: Entry) => (entry.kind === 'time' ? entry.description : `${entry.purpose} · ${journeyText(entry)}`)
const quantity = (entry: Entry) => (entry.kind === 'time' ? formatDuration(entry.duration_minutes) : `${formatKilometers(entry.distance_meters, locale.value)} km`)
</script>

<template>
  <div
    v-if="org"
    class="overview-page"
  >
    <h1>{{ t('overview.title') }}</h1>
    <div
      v-if="failed"
      class="form-alert"
      role="alert"
    >
      <p>{{ t('catalog.loadError') }}</p>
      <button
        type="button"
        class="button button-secondary"
        data-testid="overview-retry"
        @click="retry"
      >
        {{ t('entries.retry') }}
      </button>
    </div>
    <p
      v-else-if="!view"
      class="muted"
    >
      {{ t('catalog.loading') }}
    </p>
    <div
      v-else
      class="overview-grid"
    >
      <section
        class="overview-work"
        data-testid="overview-work"
      >
        <h2 :id="`${uid}-work`">
          {{ t('overview.yourWork') }}
        </h2>
        <table
          class="overview-table"
          :aria-labelledby="`${uid}-work`"
        >
          <thead>
            <tr>
              <td />
              <th
                scope="col"
                class="num"
              >
                {{ monthLabel(today.slice(0, 7), locale, false) }}
              </th>
              <th
                scope="col"
                class="num"
              >
                {{ year }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in work"
              :key="row.label"
            >
              <th scope="row">
                {{ t(row.label) }}
              </th>
              <td
                v-for="(value, index) in row.cells"
                :key="index"
                class="num"
              >
                {{ value }}
              </td>
            </tr>
          </tbody>
        </table>
      </section>

      <section
        class="overview-target"
        data-testid="overview-target"
      >
        <h2>{{ t('overview.target', { year }) }}</h2>
        <template v-if="view.target">
          <p class="overview-progress">
            <TargetBar :bp="view.target.progress_bp" />
          </p>
          <p class="muted">
            {{ t('overview.targetOf', { actual: formatDuration(view.target.actual_minutes), target: formatDuration(view.target.target_minutes) }) }} ·
            {{ view.target.remaining_minutes ? t('overview.toGo', { hours: formatDuration(view.target.remaining_minutes) }) : t('overview.reached') }}
          </p>
        </template>
        <p v-else>
          {{ t('overview.noTarget', { year }) }}
          <RouterLink :to="{ path: `/o/${org.slug}/reports`, query: { view: 'targets' } }">
            {{ t('overview.setTarget') }}
          </RouterLink>
        </p>
      </section>

      <section
        class="overview-outstanding"
        data-testid="overview-outstanding"
      >
        <div class="overview-head">
          <h2>{{ t('overview.outstanding') }}</h2>
          <RouterLink :to="`/o/${org.slug}/billing`">
            {{ t('overview.openBilling') }}
          </RouterLink>
        </div>
        <template v-if="view.outstanding.time_minutes || view.outstanding.mileage_meters">
          <dl class="facts">
            <dt>{{ t('reports.hours') }}</dt>
            <dd>{{ formatDuration(view.outstanding.time_minutes) }}</dd>
            <dt>{{ t('reports.km') }}</dt>
            <dd>{{ formatKilometers(view.outstanding.mileage_meters, locale) }}</dd>
          </dl>
          <p class="muted">
            <template v-if="view.outstanding.oldest_work_date">
              {{ t('overview.oldest', { date: formatDate(view.outstanding.oldest_work_date, locale) }) }}
            </template>
            {{ t('overview.outstandingNote') }}
          </p>
        </template>
        <p
          v-else
          class="muted"
        >
          {{ t('overview.nothingOutstanding') }}
        </p>
      </section>

      <section
        class="overview-recent"
        data-testid="overview-recent"
      >
        <h2>{{ t('overview.recent') }}</h2>
        <ul v-if="view.entries.length">
          <li
            v-for="entry in view.entries"
            :key="entry.id"
          >
            <span class="overview-when">{{ formatDate(entry.work_date, locale) }}</span>
            <span class="overview-what">
              {{ describe(entry) }}
              <span class="muted">{{ entry.customer?.name ?? t('projects.internal') }} › {{ entry.project.name }}</span>
            </span>
            <span class="overview-quantity">{{ quantity(entry) }}</span>
          </li>
        </ul>
        <p
          v-else
          class="muted overview-nothing"
        >
          {{ t('overview.nothingYet') }}
        </p>
        <p class="overview-foot">
          <RouterLink :to="{ path: `/o/${org.slug}/entries`, query: { user_id: me } }">
            {{ t('overview.allEntries') }}
          </RouterLink>
        </p>
      </section>
    </div>
  </div>
  <NotFoundView v-else-if="!checking" />
</template>

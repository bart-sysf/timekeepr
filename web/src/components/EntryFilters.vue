<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useWide } from '@/composables/useWide'
import { activeFilters, isEntryDate, MAX_SEARCH_RUNES, type EntryFilters } from '@/lib/entries'
import { memberOption, refLabel, showsPerson, type EntryOptions } from '@/lib/entryOptions'

/** `hideSearch`, `hideState` and `hideDates` serve a screen that has no search, or picks the state or period itself. */
const props = defineProps<{ filters: EntryFilters; options: EntryOptions; hideSearch?: boolean; hideState?: boolean; hideDates?: boolean }>()
const emit = defineEmits<{ change: [patch: Partial<EntryFilters>, replace?: boolean]; clear: [] }>()
const { t } = useI18n()
const uid = useId()
const wide = useWide()
const expanded = ref(false)
const count = computed(() => activeFilters(props.hideState ? { ...props.filters, state: '' } : props.filters))
const showPerson = computed(() => showsPerson(props.options.members))
const byName = <T extends { name: string }>(list: T[]) => [...list].sort((a, b) => a.name.localeCompare(b.name))

// The text and date inputs keep their own value, so a half-typed date or search
// is never overwritten by the URL it has not reached yet.
const search = ref('')
const from = ref('')
const to = ref('')
let sent = ''
let timer: ReturnType<typeof setTimeout> | undefined

watch(
  () => props.filters.q,
  (q) => {
    if (q === sent && search.value !== '') return
    clearTimeout(timer)
    sent = q
    search.value = q
  },
  { immediate: true },
)
watch(() => props.filters.date_from, (value) => (from.value = value), { immediate: true })
watch(() => props.filters.date_to, (value) => (to.value = value), { immediate: true })
onBeforeUnmount(() => clearTimeout(timer))

function onSearch() {
  clearTimeout(timer)
  timer = setTimeout(() => {
    sent = search.value
    emit('change', { q: search.value }, true)
  }, 300)
}
function onDate(field: 'date_from' | 'date_to', value: string) {
  if (value === '' || isEntryDate(value)) emit('change', { [field]: value })
}
function onSelect(field: keyof EntryFilters, event: Event) {
  emit('change', { [field]: (event.target as HTMLSelectElement).value })
}
function onToggle(event: Event) {
  if (!wide.value) expanded.value = (event.target as HTMLDetailsElement).open
}
function clear() {
  clearTimeout(timer)
  sent = ''
  search.value = ''
  from.value = ''
  to.value = ''
  emit('clear')
}

const dateOrder = computed(() => (props.filters.date_from && props.filters.date_to && props.filters.date_from > props.filters.date_to ? t('entries.dateOrder') : ''))
</script>

<template>
  <details
    class="entry-filters"
    :open="wide || expanded"
    data-testid="filters"
    @toggle="onToggle"
  >
    <summary data-testid="filters-summary">
      {{ count ? t('entries.filtersActive', { count }) : t('entries.filters') }}
    </summary>
    <div class="entry-row">
      <div
        v-if="!hideSearch"
        class="field field-wide"
      >
        <label :for="`${uid}-q`">{{ t('entries.search') }}</label>
        <input
          :id="`${uid}-q`"
          v-model="search"
          type="search"
          :maxlength="MAX_SEARCH_RUNES"
          autocomplete="off"
          data-testid="filter-q"
          @input="onSearch"
        >
      </div>
      <div
        v-if="!hideDates"
        class="field field-narrow"
      >
        <label :for="`${uid}-from`">{{ t('entries.dateFrom') }}</label>
        <input
          :id="`${uid}-from`"
          v-model="from"
          type="date"
          min="2000-01-01"
          max="2099-12-31"
          data-testid="filter-date-from"
          @change="onDate('date_from', from)"
        >
      </div>
      <div
        v-if="!hideDates"
        class="field field-narrow"
      >
        <label :for="`${uid}-to`">{{ t('entries.dateTo') }}</label>
        <input
          :id="`${uid}-to`"
          v-model="to"
          type="date"
          min="2000-01-01"
          max="2099-12-31"
          :aria-invalid="dateOrder ? 'true' : undefined"
          :aria-describedby="dateOrder ? `${uid}-to-error` : undefined"
          data-testid="filter-date-to"
          @change="onDate('date_to', to)"
        >
        <p
          v-if="dateOrder"
          :id="`${uid}-to-error`"
          class="field-error"
          data-testid="field-error"
        >
          {{ dateOrder }}
        </p>
      </div>
      <div class="field">
        <label :for="`${uid}-kind`">{{ t('entries.kind') }}</label>
        <select
          :id="`${uid}-kind`"
          :value="filters.kind"
          data-testid="filter-kind"
          @change="onSelect('kind', $event)"
        >
          <option value="">
            {{ t('entries.all') }}
          </option>
          <option value="time">
            {{ t('entries.kindTime') }}
          </option>
          <option value="mileage">
            {{ t('entries.kindMileage') }}
          </option>
        </select>
      </div>
      <div class="field">
        <label :for="`${uid}-customer`">{{ t('entries.customer') }}</label>
        <select
          :id="`${uid}-customer`"
          :value="filters.customer_id"
          data-testid="filter-customer"
          @change="onSelect('customer_id', $event)"
        >
          <option value="">
            {{ t('entries.all') }}
          </option>
          <option value="none">
            {{ t('projects.internal') }}
          </option>
          <option
            v-for="customer in byName(options.customers)"
            :key="customer.id"
            :value="customer.id"
          >
            {{ refLabel(customer, t) }}
          </option>
        </select>
      </div>
      <div class="field">
        <label :for="`${uid}-project`">{{ t('entries.project') }}</label>
        <select
          :id="`${uid}-project`"
          :value="filters.project_id"
          data-testid="filter-project"
          @change="onSelect('project_id', $event)"
        >
          <option value="">
            {{ t('entries.all') }}
          </option>
          <option
            v-for="project in byName(options.projects)"
            :key="project.id"
            :value="project.id"
          >
            {{ refLabel(project, t) }}
          </option>
        </select>
      </div>
      <div
        v-if="showPerson"
        class="field"
      >
        <label :for="`${uid}-person`">{{ t('entries.person') }}</label>
        <select
          :id="`${uid}-person`"
          :value="filters.user_id"
          data-testid="filter-person"
          @change="onSelect('user_id', $event)"
        >
          <option value="">
            {{ t('entries.all') }}
          </option>
          <option
            v-for="member in options.members"
            :key="member.id"
            :value="member.id"
          >
            {{ memberOption(member, t) }}
          </option>
        </select>
      </div>
      <div class="field">
        <label :for="`${uid}-work-type`">{{ t('entries.workType') }}</label>
        <select
          :id="`${uid}-work-type`"
          :value="filters.work_type_id"
          data-testid="filter-work-type"
          @change="onSelect('work_type_id', $event)"
        >
          <option value="">
            {{ t('entries.all') }}
          </option>
          <option
            v-for="workType in byName(options.workTypes)"
            :key="workType.id"
            :value="workType.id"
          >
            {{ refLabel(workType, t) }}
          </option>
        </select>
      </div>
      <div
        v-if="!hideState"
        class="field"
      >
        <label :for="`${uid}-state`">{{ t('entries.state') }}</label>
        <select
          :id="`${uid}-state`"
          :value="filters.state"
          data-testid="filter-state"
          @change="onSelect('state', $event)"
        >
          <option value="">
            {{ t('entries.stateAll') }}
          </option>
          <option value="unprocessed">
            {{ t('entries.stateOpen') }}
          </option>
          <option value="processed">
            {{ t('entries.stateProcessed') }}
          </option>
          <option value="non_billable">
            {{ t('entries.stateNonBillable') }}
          </option>
        </select>
      </div>
      <button
        type="button"
        class="button button-secondary entry-clear"
        data-testid="clear-filters"
        @click="clear"
      >
        {{ t('entries.clearFilters') }}
      </button>
    </div>
    <p
      v-if="filters.work_type_id"
      class="muted"
      data-testid="work-type-note"
    >
      {{ t('entries.workTypeNote') }}
    </p>
  </details>
</template>

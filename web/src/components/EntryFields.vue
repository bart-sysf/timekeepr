<script setup lang="ts">
import { computed, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RulesCache } from '@/composables/useWorkTypeRules'
import { formatDuration } from '@/lib/duration'
import { resolvePreview, type Entry, type EntryKind, type TimeEntry } from '@/lib/entries'
import { applyReturnTrip, applyRoute, syncNextDay, type EntryForm, type EntryMode, type SlotErrors } from '@/lib/entryForm'
import { personOptions, projectGroups, showsPerson, workTypeOptions, type EntryOptions } from '@/lib/entryOptions'
import type { Organization } from '@/lib/session'
import { startEndMinutes } from '@/lib/timing'
import DurationInput from './DurationInput.vue'
import FormField from './FormField.vue'

const props = defineProps<{
  org: Organization
  mode: EntryMode
  errors: SlotErrors
  options: EntryOptions
  rules: RulesCache
  /** The entry being edited; its archived references stay selectable. */
  current?: Entry
}>()
const form = defineModel<EntryForm>('model', { required: true })
const { t, locale } = useI18n()
const uid = useId()
const id = (name: string) => `${uid}-${name}`

const hasTime = computed(() => props.mode !== 'mileage')
const hasMileage = computed(() => props.mode !== 'time')
const editing = computed(() => props.current !== undefined)

const people = computed(() => personOptions(props.options.members, props.current?.user.id, t))
const showPerson = computed(() => showsPerson(props.options.members))
const groups = computed(() => projectGroups(props.options.projects, props.current, t))
const workTypes = computed(() => workTypeOptions(props.options.workTypes, props.current, t))
const routes = computed(() => props.options.routes.filter((r) => !r.archived))

const project = computed(() => props.options.projects.find((p) => p.id === form.value.projectId))
watch(
  () => (hasTime.value ? form.value.projectId : ''),
  (projectId) => void props.rules.ensure(props.org.id, projectId),
  { immediate: true },
)

function defaultLabel(kind: EntryKind): string {
  const billable = resolvePreview(kind, project.value, props.rules.rules.get(form.value.projectId), form.value.workTypeId)
  if (billable === null) return t('history.default')
  return t('entries.billableDefault', { value: billable ? t('catalog.billable') : t('catalog.notBillable') })
}

// An edited start/end entry keeps the zone it was registered in.
const storedZone = computed(() => (props.current as TimeEntry | undefined)?.timing?.timezone)
const zone = computed(() => storedZone.value ?? props.org.timezone)
const zoneHint = computed(() => (storedZone.value && storedZone.value !== props.org.timezone ? t('entries.timezoneHint', { zone: storedZone.value }) : undefined))

const computedTiming = computed(() => {
  const { date, start, end, nextDay } = form.value
  return date && start && end ? startEndMinutes(date, start, end, nextDay, zone.value) : null
})
const startPreviewError = computed(() => (computedTiming.value && !computedTiming.value.ok && computedTiming.value.reason === 'start_nonexistent' ? t('entries.dstError') : ''))
const endPreviewError = computed(() => {
  const result = computedTiming.value
  if (!result || result.ok) return ''
  if (result.reason === 'end_nonexistent') return t('entries.dstError')
  if (result.reason === 'not_after_start') return t('errors.notAfterStart')
  return result.reason === 'range' ? t('duration.range') : ''
})
const endPreview = computed(() => (computedTiming.value?.ok ? `= ${formatDuration(computedTiming.value.minutes)}` : undefined))

function onRoute(event: Event) {
  const route = routes.value.find((r) => r.id === (event.target as HTMLSelectElement).value)
  applyRoute(form.value, route, props.options.projects, locale.value)
}
function onReturnTrip() {
  applyReturnTrip(form.value, props.options.routes, locale.value)
}
</script>

<template>
  <div class="entry-fields">
    <p
      class="muted required-note"
      data-testid="required-note"
    >
      {{ t('form.requiredNote') }}
    </p>
    <div class="entry-row">
      <FormField
        :id="id('date')"
        :label="t('entries.date')"
        :error="errors.date"
        class="field-narrow"
      >
        <template #default="{ describedBy }">
          <input
            :id="id('date')"
            v-model="form.date"
            type="date"
            min="2000-01-01"
            max="2099-12-31"
            :aria-invalid="errors.date ? 'true' : undefined"
            :aria-describedby="describedBy"
            aria-required="true"
            data-testid="entry-date"
          >
        </template>
      </FormField>
      <FormField
        v-if="showPerson"
        :id="id('person')"
        :label="t('entries.person')"
        :error="errors.user"
      >
        <template #default="{ describedBy }">
          <select
            :id="id('person')"
            v-model="form.userId"
            :aria-invalid="errors.user ? 'true' : undefined"
            :aria-describedby="describedBy"
            aria-required="true"
            data-testid="entry-person"
          >
            <option
              v-if="!form.userId"
              value=""
            />
            <option
              v-for="option in people"
              :key="option.id"
              :value="option.id"
            >
              {{ option.label }}
            </option>
          </select>
        </template>
      </FormField>
      <FormField
        :id="id('project')"
        :label="t('entries.project')"
        :error="errors.project"
        class="field-wide"
      >
        <template #default="{ describedBy }">
          <select
            :id="id('project')"
            v-model="form.projectId"
            :aria-invalid="errors.project ? 'true' : undefined"
            :aria-describedby="describedBy"
            aria-required="true"
            data-testid="entry-project"
          >
            <option value="">
              {{ t('entries.chooseProject') }}
            </option>
            <optgroup
              v-for="group in groups"
              :key="group.key"
              :label="group.label"
            >
              <option
                v-for="option in group.options"
                :key="option.id"
                :value="option.id"
              >
                {{ option.label }}
              </option>
            </optgroup>
          </select>
        </template>
      </FormField>
      <FormField
        v-if="hasTime"
        :id="id('work-type')"
        :label="t('entries.workType')"
        :error="errors.workType"
      >
        <template #default="{ describedBy }">
          <select
            :id="id('work-type')"
            v-model="form.workTypeId"
            :aria-invalid="errors.workType ? 'true' : undefined"
            :aria-describedby="describedBy"
            aria-required="true"
            data-testid="entry-work-type"
          >
            <option value="">
              {{ t('entries.chooseWorkType') }}
            </option>
            <option
              v-for="option in workTypes"
              :key="option.id"
              :value="option.id"
            >
              {{ option.label }}
            </option>
          </select>
        </template>
      </FormField>
    </div>

    <template v-if="hasTime">
      <div class="entry-row">
        <fieldset class="segmented">
          <legend>{{ t('entries.timingLabel') }}</legend>
          <div class="segmented-options">
            <input
              :id="id('by-duration')"
              v-model="form.timing"
              type="radio"
              :name="id('timing')"
              value="duration"
              data-testid="timing-duration"
            >
            <label :for="id('by-duration')">{{ t('entries.byDuration') }}</label>
            <input
              :id="id('by-start-end')"
              v-model="form.timing"
              type="radio"
              :name="id('timing')"
              value="startEnd"
              data-testid="timing-start-end"
            >
            <label :for="id('by-start-end')">{{ t('entries.byStartEnd') }}</label>
          </div>
        </fieldset>
        <DurationInput
          v-if="form.timing === 'duration'"
          :id="id('duration')"
          v-model="form.duration"
          :label="t('entries.duration')"
          :error="errors.duration"
        />
        <template v-else>
          <FormField
            :id="id('start')"
            :label="t('entries.start')"
            :error="errors.start || startPreviewError"
            :hint="zoneHint"
            class="field-narrow"
          >
            <template #default="{ describedBy }">
              <input
                :id="id('start')"
                v-model="form.start"
                type="time"
                step="60"
                :aria-invalid="errors.start || startPreviewError ? 'true' : undefined"
                :aria-describedby="describedBy"
                aria-required="true"
                data-testid="entry-start"
                @input="syncNextDay(form)"
              >
            </template>
          </FormField>
          <FormField
            :id="id('end')"
            :label="t('entries.end')"
            :error="errors.end || endPreviewError"
            :hint="endPreview"
            class="field-narrow"
          >
            <template #default="{ describedBy }">
              <input
                :id="id('end')"
                v-model="form.end"
                type="time"
                step="60"
                :aria-invalid="errors.end || endPreviewError ? 'true' : undefined"
                :aria-describedby="describedBy"
                aria-required="true"
                data-testid="entry-end"
                @input="syncNextDay(form)"
              >
            </template>
          </FormField>
          <div class="field field-check">
            <label class="check">
              <input
                v-model="form.nextDay"
                type="checkbox"
                :aria-invalid="errors.nextDay ? 'true' : undefined"
                :aria-describedby="errors.nextDay ? id('next-day-error') : undefined"
                data-testid="entry-next-day"
                @change="form.nextDayTouched = true"
              >
              {{ t('entries.nextDay') }}
              <span class="optional">{{ t('form.optional') }}</span>
            </label>
            <p
              v-if="errors.nextDay"
              :id="id('next-day-error')"
              class="field-error"
              data-testid="field-error"
            >
              {{ errors.nextDay }}
            </p>
          </div>
        </template>
        <FormField
          :id="id('time-billable')"
          :label="mode === 'both' ? t('entries.billableTime') : t('entries.billable')"
          :error="errors.timeBillable"
          optional
        >
          <template #default="{ describedBy }">
            <select
              :id="id('time-billable')"
              v-model="form.timeBillable"
              :aria-invalid="errors.timeBillable ? 'true' : undefined"
              :aria-describedby="describedBy"
              data-testid="entry-time-billable"
            >
              <option value="">
                {{ defaultLabel('time') }}
              </option>
              <option value="true">
                {{ t('catalog.billable') }}
              </option>
              <option value="false">
                {{ t('catalog.notBillable') }}
              </option>
            </select>
          </template>
        </FormField>
      </div>
      <div class="entry-row">
        <FormField
          :id="id('description')"
          :label="t('entries.description')"
          :error="errors.description"
          class="field-grow"
        >
          <template #default="{ describedBy }">
            <textarea
              :id="id('description')"
              v-model="form.description"
              rows="1"
              maxlength="2000"
              :aria-invalid="errors.description ? 'true' : undefined"
              :aria-describedby="describedBy"
              aria-required="true"
              data-testid="entry-description"
            />
          </template>
        </FormField>
        <slot
          v-if="!hasMileage"
          name="actions"
        />
      </div>
    </template>

    <template v-if="hasMileage">
      <div class="entry-row">
        <FormField
          v-if="!editing"
          :id="id('route')"
          :label="t('entries.route')"
          optional
        >
          <template #default>
            <select
              :id="id('route')"
              :value="form.routeId"
              data-testid="entry-route"
              @change="onRoute"
            >
              <option value="">
                {{ t('entries.noRoute') }}
              </option>
              <option
                v-for="route in routes"
                :key="route.id"
                :value="route.id"
              >
                {{ route.name }}
              </option>
            </select>
          </template>
        </FormField>
        <div class="field field-check">
          <label class="check">
            <input
              v-model="form.returnTrip"
              :aria-invalid="errors.returnTrip ? 'true' : undefined"
              type="checkbox"
              data-testid="entry-return-trip"
              @change="onReturnTrip"
            >
            {{ t('entries.returnTrip') }}
            <span class="optional">{{ t('form.optional') }}</span>
          </label>
          <p
            v-if="errors.returnTrip"
            class="field-error"
            data-testid="field-error"
          >
            {{ errors.returnTrip }}
          </p>
        </div>
        <FormField
          :id="id('origin')"
          :label="t('entries.origin')"
          :error="errors.origin"
        >
          <template #default="{ describedBy }">
            <input
              :id="id('origin')"
              v-model="form.origin"
              type="text"
              maxlength="200"
              autocomplete="off"
              :aria-invalid="errors.origin ? 'true' : undefined"
              :aria-describedby="describedBy"
              aria-required="true"
              data-testid="entry-origin"
            >
          </template>
        </FormField>
        <FormField
          :id="id('destination')"
          :label="t('entries.destination')"
          :error="errors.destination"
        >
          <template #default="{ describedBy }">
            <input
              :id="id('destination')"
              v-model="form.destination"
              type="text"
              maxlength="200"
              autocomplete="off"
              :aria-invalid="errors.destination ? 'true' : undefined"
              :aria-describedby="describedBy"
              aria-required="true"
              data-testid="entry-destination"
            >
          </template>
        </FormField>
        <FormField
          :id="id('distance')"
          :label="t('entries.distance')"
          :error="errors.distance"
          class="field-narrow"
        >
          <template #default="{ describedBy }">
            <input
              :id="id('distance')"
              v-model="form.distance"
              type="text"
              inputmode="decimal"
              autocomplete="off"
              :aria-invalid="errors.distance ? 'true' : undefined"
              :aria-describedby="describedBy"
              aria-required="true"
              data-testid="entry-distance"
            >
          </template>
        </FormField>
      </div>
      <div class="entry-row">
        <FormField
          :id="id('purpose')"
          :label="t('entries.purpose')"
          :error="errors.purpose"
          class="field-grow"
        >
          <template #default="{ describedBy }">
            <input
              :id="id('purpose')"
              v-model="form.purpose"
              type="text"
              maxlength="500"
              autocomplete="off"
              :aria-invalid="errors.purpose ? 'true' : undefined"
              :aria-describedby="describedBy"
              aria-required="true"
              data-testid="entry-purpose"
              @input="form.purposeTouched = true"
            >
          </template>
        </FormField>
        <FormField
          :id="id('mileage-billable')"
          :label="mode === 'both' ? t('entries.billableMileage') : t('entries.billable')"
          :error="errors.mileageBillable"
          optional
        >
          <template #default="{ describedBy }">
            <select
              :id="id('mileage-billable')"
              v-model="form.mileageBillable"
              :aria-invalid="errors.mileageBillable ? 'true' : undefined"
              :aria-describedby="describedBy"
              data-testid="entry-mileage-billable"
            >
              <option value="">
                {{ defaultLabel('mileage') }}
              </option>
              <option value="true">
                {{ t('catalog.billable') }}
              </option>
              <option value="false">
                {{ t('catalog.notBillable') }}
              </option>
            </select>
          </template>
        </FormField>
        <slot name="actions" />
      </div>
    </template>
  </div>
</template>

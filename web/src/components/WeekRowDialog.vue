<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EntryKind } from '@/lib/entries'
import { projectGroups, workTypeOptions, type EntryOptions } from '@/lib/entryOptions'
import { localMileageKey, localTimeKey, type LocalMileageRow, type LocalTimeRow } from '@/lib/week'
import FormField from './FormField.vue'
import RecordDialog from './RecordDialog.vue'

const props = defineProps<{ kind: EntryKind | null; options: EntryOptions; existing: string[] }>()
const emit = defineEmits<{ close: []; addTime: [row: LocalTimeRow]; addMileage: [row: LocalMileageRow] }>()
const { t } = useI18n()
const id = useId()

const blank = () => ({ route: '', project: '', workType: '', origin: '', destination: '', returnTrip: false })
const form = reactive(blank())
const errors = ref<Record<string, string>>({})
// The kind stays while the dialog closes.
const shown = ref<EntryKind>('time')
watch(
  () => props.kind,
  (kind) => {
    if (!kind) return
    shown.value = kind
    Object.assign(form, blank())
    errors.value = {}
  },
  { immediate: true },
)

const projects = computed(() => projectGroups(props.options.projects, undefined, t))
const workTypes = computed(() => workTypeOptions(props.options.workTypes, undefined, t))
const routes = computed(() => props.options.routes.filter((r) => !r.archived))

function chooseRoute() {
  const route = routes.value.find((r) => r.id === form.route)
  if (!route) return
  form.origin = route.origin
  form.destination = route.destination
  const preferred = route.default_project?.id
  if (preferred && props.options.projects.some((p) => p.id === preferred && !p.archived)) form.project = preferred
}

function place(value: string): string {
  if (!value) return t('errors.required')
  return [...value].length > 200 ? t('errors.invalid') : ''
}

function submit() {
  const required = (value: string) => (value ? '' : t('errors.required'))
  const next: Record<string, string> = { project: required(form.project) }
  const origin = form.origin.trim()
  const destination = form.destination.trim()
  if (shown.value === 'time') {
    next.workType = required(form.workType)
  } else {
    next.origin = place(origin)
    next.destination = place(destination)
  }
  errors.value = next
  if (Object.values(next).some(Boolean)) return
  const time = { project_id: form.project, work_type_id: form.workType, carried: false }
  const trip = { project_id: form.project, origin, destination, return_trip: form.returnTrip, carried: false }
  if (props.existing.includes(shown.value === 'time' ? localTimeKey(time) : localMileageKey(trip))) {
    errors.value = { project: t('week.rowExists') }
  } else if (shown.value === 'time') {
    emit('addTime', time)
  } else {
    emit('addMileage', trip)
  }
}
</script>

<template>
  <RecordDialog
    :open="kind !== null"
    data-testid="week-row-dialog"
    :title="shown === 'time' ? t('week.addTimeRow') : t('week.addMileageRow')"
    :submit-label="t('week.addRow')"
    @close="emit('close')"
    @submit="submit"
  >
    <FormField
      v-if="shown === 'mileage'"
      :id="`${id}-route`"
      :label="t('entries.route')"
    >
      <select
        :id="`${id}-route`"
        v-model="form.route"
        data-testid="week-row-route"
        @change="chooseRoute"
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
    </FormField>
    <FormField
      :id="`${id}-project`"
      :label="t('entries.project')"
      :error="errors.project"
    >
      <template #default="{ describedBy }">
        <select
          :id="`${id}-project`"
          v-model="form.project"
          data-testid="week-row-project"
          :aria-invalid="errors.project ? 'true' : undefined"
          :aria-describedby="describedBy"
        >
          <option value="">
            {{ t('entries.chooseProject') }}
          </option>
          <optgroup
            v-for="group in projects"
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
      v-if="shown === 'time'"
      :id="`${id}-work-type`"
      :label="t('entries.workType')"
      :error="errors.workType"
    >
      <template #default="{ describedBy }">
        <select
          :id="`${id}-work-type`"
          v-model="form.workType"
          data-testid="week-row-work-type"
          :aria-invalid="errors.workType ? 'true' : undefined"
          :aria-describedby="describedBy"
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
    <template v-else>
      <FormField
        :id="`${id}-origin`"
        :label="t('entries.origin')"
        :error="errors.origin"
      >
        <template #default="{ describedBy }">
          <input
            :id="`${id}-origin`"
            v-model="form.origin"
            type="text"
            data-testid="week-row-origin"
            :aria-invalid="errors.origin ? 'true' : undefined"
            :aria-describedby="describedBy"
          >
        </template>
      </FormField>
      <FormField
        :id="`${id}-destination`"
        :label="t('entries.destination')"
        :error="errors.destination"
      >
        <template #default="{ describedBy }">
          <input
            :id="`${id}-destination`"
            v-model="form.destination"
            type="text"
            data-testid="week-row-destination"
            :aria-invalid="errors.destination ? 'true' : undefined"
            :aria-describedby="describedBy"
          >
        </template>
      </FormField>
      <label class="check">
        <input
          v-model="form.returnTrip"
          type="checkbox"
          data-testid="week-row-return"
        >
        {{ t('entries.returnTrip') }}
      </label>
    </template>
  </RecordDialog>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { createRecord, updateRecord, type Project, type Route } from '@/lib/catalog'
import { kilometersText, parseKilometers } from '@/lib/distance'
import type { Organization } from '@/lib/session'
import FormField from './FormField.vue'
import RecordDialog from './RecordDialog.vue'

const props = defineProps<{
  open: boolean
  org: Organization
  /** The active projects to choose from. */
  projects: Project[]
  route?: Route
  /** Starting values for a new route. */
  prefill?: { name: string; origin: string; destination: string; distance_meters: number | null; default_project_id: string | null }
}>()
const emit = defineEmits<{ close: []; saved: [Route]; reload: [] }>()
const { t, locale } = useI18n()
const uid = useId()
const form = useFormState()
const name = ref('')
const origin = ref('')
const destination = ref('')
const distance = ref('')
const projectId = ref('')
const distanceError = ref('')

// An archived default project stays selectable while editing the route that has it.
const options = computed(() => {
  const current = props.route?.default_project
  const list = props.projects.map((p) => ({ id: p.id, label: p.name }))
  if (current?.archived && !list.some((o) => o.id === current.id)) {
    list.push({ id: current.id, label: t('routes.archivedOption', { name: current.name }) })
  }
  return list
})

watch(
  () => [props.open, props.route] as const,
  ([open]) => {
    if (!open) return
    const start = props.route ?? props.prefill
    const meters = start?.distance_meters
    name.value = start?.name ?? ''
    origin.value = start?.origin ?? ''
    destination.value = start?.destination ?? ''
    distance.value = meters ? kilometersText(meters, locale.value) : ''
    projectId.value = props.route ? (props.route.default_project?.id ?? '') : (props.prefill?.default_project_id ?? '')
    distanceError.value = ''
    form.reset()
  },
  { immediate: true },
)

const DISTANCE_KEYS = { invalid: 'errors.distanceInvalid', precision: 'errors.distancePrecision', range: 'errors.distanceRange' } as const

async function submit() {
  form.reset()
  distanceError.value = ''
  const km = parseKilometers(distance.value)
  if (!km.ok) {
    distanceError.value = t(DISTANCE_KEYS[km.reason])
    return
  }
  form.busy.value = true
  const body = {
    name: name.value,
    origin: origin.value,
    destination: destination.value,
    distance_meters: km.meters,
    default_project_id: projectId.value || null,
  }
  const result = props.route
    ? await updateRecord<Route>(props.org.id, 'routes', props.route.id, props.route.version, body)
    : await createRecord<Route>(props.org.id, 'routes', body)
  form.busy.value = false
  if (result.ok) emit('saved', result.data)
  else form.fail(result)
}
</script>

<template>
  <RecordDialog
    :open="open"
    :title="route ? t('routes.edit') : t('routes.new')"
    :busy="form.busy.value"
    :alert="form.alertMessage.value"
    :conflict="form.alertKind.value === 'conflict'"
    @close="emit('close')"
    @submit="submit"
    @reload="emit('reload')"
  >
    <FormField
      :id="`${uid}-name`"
      :label="t('routes.name')"
      :error="form.fieldError('name')"
    >
      <template #default="{ describedBy }">
        <input
          :id="`${uid}-name`"
          v-model="name"
          type="text"
          autocomplete="off"
          :aria-invalid="form.fieldError('name') ? 'true' : undefined"
          :aria-describedby="describedBy"
          data-testid="route-name"
        >
      </template>
    </FormField>
    <FormField
      :id="`${uid}-origin`"
      :label="t('routes.origin')"
      :error="form.fieldError('origin')"
    >
      <template #default="{ describedBy }">
        <input
          :id="`${uid}-origin`"
          v-model="origin"
          type="text"
          autocomplete="off"
          :aria-describedby="describedBy"
          data-testid="route-origin"
        >
      </template>
    </FormField>
    <FormField
      :id="`${uid}-destination`"
      :label="t('routes.destination')"
      :error="form.fieldError('destination')"
    >
      <template #default="{ describedBy }">
        <input
          :id="`${uid}-destination`"
          v-model="destination"
          type="text"
          autocomplete="off"
          :aria-describedby="describedBy"
          data-testid="route-destination"
        >
      </template>
    </FormField>
    <FormField
      :id="`${uid}-distance`"
      :label="t('routes.distance')"
      :error="distanceError || form.fieldError('distance_meters')"
    >
      <template #default="{ describedBy }">
        <input
          :id="`${uid}-distance`"
          v-model="distance"
          type="text"
          inputmode="decimal"
          autocomplete="off"
          :aria-invalid="distanceError || form.fieldError('distance_meters') ? 'true' : undefined"
          :aria-describedby="describedBy"
          data-testid="route-distance"
        >
      </template>
    </FormField>
    <FormField
      :id="`${uid}-project`"
      :label="t('routes.defaultProject')"
      :error="form.fieldError('default_project_id')"
    >
      <template #default="{ describedBy }">
        <select
          :id="`${uid}-project`"
          v-model="projectId"
          :aria-describedby="describedBy"
          data-testid="route-project"
        >
          <option value="">
            {{ t('routes.noDefault') }}
          </option>
          <option
            v-for="option in options"
            :key="option.id"
            :value="option.id"
          >
            {{ option.label }}
          </option>
        </select>
      </template>
    </FormField>
  </RecordDialog>
</template>

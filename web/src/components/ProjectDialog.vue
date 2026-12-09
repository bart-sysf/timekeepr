<script setup lang="ts">
import { ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { createRecord, type Customer, type Project } from '@/lib/catalog'
import type { Organization } from '@/lib/session'
import FormField from './FormField.vue'
import RecordDialog from './RecordDialog.vue'

const props = defineProps<{
  open: boolean
  org: Organization
  /** The active customers to choose from. */
  customers: Customer[]
  /** The customer chosen when the dialog opens; '' means an internal project. */
  initialCustomerId?: string
}>()
const emit = defineEmits<{ close: []; saved: [Project] }>()
const { t } = useI18n()
const uid = useId()
const form = useFormState()
const name = ref('')
const notes = ref('')
const customerId = ref('')
const timeBillable = ref(true)
const mileageBillable = ref(true)
// The defaults follow the customer choice until the person sets them.
let touched = false

watch(
  () => props.open,
  (open) => {
    if (!open) return
    name.value = ''
    notes.value = ''
    customerId.value = props.initialCustomerId ?? ''
    timeBillable.value = mileageBillable.value = customerId.value !== ''
    touched = false
    form.reset()
  },
  { immediate: true },
)
watch(customerId, (id) => {
  if (!touched) timeBillable.value = mileageBillable.value = id !== ''
})

async function submit() {
  form.busy.value = true
  form.reset()
  const result = await createRecord<Project>(props.org.id, 'projects', {
    name: name.value,
    notes: notes.value,
    customer_id: customerId.value || null,
    time_billable_default: timeBillable.value,
    mileage_billable_default: mileageBillable.value,
  })
  form.busy.value = false
  if (result.ok) emit('saved', result.data)
  else form.fail(result)
}
</script>

<template>
  <RecordDialog
    :open="open"
    :title="t('projects.new')"
    :busy="form.busy.value"
    :alert="form.alertMessage.value"
    @close="emit('close')"
    @submit="submit"
  >
    <FormField
      :id="`${uid}-name`"
      :label="t('catalog.name')"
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
          data-testid="project-name"
        >
      </template>
    </FormField>
    <FormField
      :id="`${uid}-customer`"
      :label="t('projects.customer')"
      :error="form.fieldError('customer_id')"
    >
      <template #default="{ describedBy }">
        <select
          :id="`${uid}-customer`"
          v-model="customerId"
          :aria-invalid="form.fieldError('customer_id') ? 'true' : undefined"
          :aria-describedby="describedBy"
          data-testid="project-customer"
        >
          <option value="">
            {{ t('projects.internalOption') }}
          </option>
          <option
            v-for="c in customers"
            :key="c.id"
            :value="c.id"
          >
            {{ c.name }}
          </option>
        </select>
      </template>
    </FormField>
    <FormField
      :id="`${uid}-notes`"
      :label="t('catalog.notes')"
      :error="form.fieldError('notes')"
    >
      <template #default="{ describedBy }">
        <textarea
          :id="`${uid}-notes`"
          v-model="notes"
          rows="3"
          :aria-describedby="describedBy"
        />
      </template>
    </FormField>
    <label class="check">
      <input
        v-model="timeBillable"
        type="checkbox"
        data-testid="project-time-default"
        @change="touched = true"
      >
      {{ t('projects.timeDefault') }}
    </label>
    <label class="check">
      <input
        v-model="mileageBillable"
        type="checkbox"
        data-testid="project-mileage-default"
        @change="touched = true"
      >
      {{ t('projects.mileageDefault') }}
    </label>
  </RecordDialog>
</template>

<script setup lang="ts">
import { ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { createRecord, updateRecord, type Customer } from '@/lib/catalog'
import type { Organization } from '@/lib/session'
import FormField from './FormField.vue'
import RecordDialog from './RecordDialog.vue'

const props = defineProps<{ open: boolean; org: Organization; customer?: Customer }>()
const emit = defineEmits<{ close: []; saved: [Customer]; reload: [] }>()
const { t } = useI18n()
const uid = useId()
const form = useFormState()
const name = ref('')
const notes = ref('')

watch(
  () => [props.open, props.customer] as const,
  ([open]) => {
    if (!open) return
    name.value = props.customer?.name ?? ''
    notes.value = props.customer?.notes ?? ''
    form.reset()
  },
  { immediate: true },
)

async function submit() {
  form.busy.value = true
  form.reset()
  const body = { name: name.value, notes: notes.value }
  const result = props.customer
    ? await updateRecord<Customer>(props.org.id, 'customers', props.customer.id, props.customer.version, body)
    : await createRecord<Customer>(props.org.id, 'customers', body)
  form.busy.value = false
  if (result.ok) emit('saved', result.data)
  else form.fail(result)
}
</script>

<template>
  <RecordDialog
    :open="open"
    :title="customer ? t('customers.edit') : t('customers.new')"
    :busy="form.busy.value"
    :alert="form.alertMessage.value"
    :conflict="form.alertKind.value === 'conflict'"
    @close="emit('close')"
    @submit="submit"
    @reload="emit('reload')"
  >
    <FormField
      :id="`${uid}-name`"
      :label="t('customers.name')"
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
          data-testid="customer-name"
        >
      </template>
    </FormField>
    <FormField
      :id="`${uid}-notes`"
      :label="t('customers.notes')"
      :error="form.fieldError('notes')"
    >
      <template #default="{ describedBy }">
        <textarea
          :id="`${uid}-notes`"
          v-model="notes"
          rows="3"
          :aria-invalid="form.fieldError('notes') ? 'true' : undefined"
          :aria-describedby="describedBy"
          data-testid="customer-notes"
        />
      </template>
    </FormField>
  </RecordDialog>
</template>

<script setup lang="ts">
import { ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { createRecord, updateRecord, type WorkType } from '@/lib/catalog'
import type { Organization } from '@/lib/session'
import FormField from './FormField.vue'
import RecordDialog from './RecordDialog.vue'

const props = defineProps<{ open: boolean; org: Organization; workType?: WorkType }>()
const emit = defineEmits<{ close: []; saved: [WorkType]; reload: [] }>()
const { t } = useI18n()
const uid = useId()
const form = useFormState()
const name = ref('')
const description = ref('')

watch(
  () => [props.open, props.workType] as const,
  ([open]) => {
    if (!open) return
    name.value = props.workType?.name ?? ''
    description.value = props.workType?.description ?? ''
    form.reset()
  },
  { immediate: true },
)

async function submit() {
  form.busy.value = true
  form.reset()
  const body = { name: name.value, description: description.value }
  const result = props.workType
    ? await updateRecord<WorkType>(props.org.id, 'work-types', props.workType.id, props.workType.version, body)
    : await createRecord<WorkType>(props.org.id, 'work-types', body)
  form.busy.value = false
  if (result.ok) emit('saved', result.data)
  else form.fail(result)
}
</script>

<template>
  <RecordDialog
    :open="open"
    :title="workType ? t('workTypes.edit') : t('workTypes.new')"
    :busy="form.busy.value"
    :alert="form.alertMessage.value"
    :conflict="form.alertKind.value === 'conflict'"
    @close="emit('close')"
    @submit="submit"
    @reload="emit('reload')"
  >
    <FormField
      :id="`${uid}-name`"
      :label="t('workTypes.name')"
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
          data-testid="work-type-name"
        >
      </template>
    </FormField>
    <FormField
      :id="`${uid}-description`"
      :label="t('workTypes.description')"
      :error="form.fieldError('description')"
    >
      <template #default="{ describedBy }">
        <textarea
          :id="`${uid}-description`"
          v-model="description"
          rows="3"
          :aria-describedby="describedBy"
        />
      </template>
    </FormField>
  </RecordDialog>
</template>

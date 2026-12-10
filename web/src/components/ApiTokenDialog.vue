<script setup lang="ts">
import { ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import type { Organization } from '@/lib/session'
import { createToken, type ApiTokenCreate, type ApiTokenCreated, type ApiTokenPreset } from '@/lib/tokens'
import FormField from './FormField.vue'
import RecordDialog from './RecordDialog.vue'

const props = defineProps<{ open: boolean; org: Organization }>()
const emit = defineEmits<{ close: []; created: [ApiTokenCreated] }>()
const { t } = useI18n()
const uid = useId()
const form = useFormState()
const label = ref('')
const preset = ref<ApiTokenPreset>('agent')
const days = ref<ApiTokenCreate['expires_in_days']>(90)

const presets = [
  { value: 'agent', testId: 'token-preset-agent', name: 'tokens.presetAgent', hint: 'tokens.presetAgentHint' },
  { value: 'agent-reports', testId: 'token-preset-reports', name: 'tokens.presetReports', hint: 'tokens.presetReportsHint' },
] as const

watch(
  () => props.open,
  (open) => {
    if (!open) return
    label.value = ''
    preset.value = 'agent'
    days.value = 90
    form.reset()
  },
  { immediate: true },
)

async function submit() {
  form.busy.value = true
  form.reset()
  const result = await createToken(props.org.id, { label: label.value, preset: preset.value, expires_in_days: days.value })
  form.busy.value = false
  if (result.ok) emit('created', result.data)
  else form.fail(result)
}
</script>

<template>
  <RecordDialog
    class="token-dialog"
    :open="open"
    :title="t('tokens.new')"
    :submit-label="t('tokens.create')"
    :busy="form.busy.value"
    :alert="form.alertMessage.value"
    @close="emit('close')"
    @submit="submit"
  >
    <FormField
      :id="`${uid}-label`"
      :label="t('tokens.label')"
      :error="form.fieldError('label')"
    >
      <template #default="{ describedBy }">
        <input
          :id="`${uid}-label`"
          v-model="label"
          type="text"
          autocomplete="off"
          required
          :aria-invalid="form.fieldError('label') ? 'true' : undefined"
          :aria-describedby="describedBy"
          data-testid="token-label"
        >
      </template>
    </FormField>
    <fieldset
      class="choices"
      :aria-describedby="form.fieldError('preset') ? `${uid}-preset-error` : undefined"
    >
      <legend>{{ t('tokens.access') }}</legend>
      <div
        v-for="option in presets"
        :key="option.value"
        class="choice"
      >
        <input
          :id="`${uid}-${option.value}`"
          v-model="preset"
          type="radio"
          :name="`${uid}-preset`"
          :value="option.value"
          :aria-describedby="`${uid}-${option.value}-hint`"
          :data-testid="option.testId"
        >
        <label :for="`${uid}-${option.value}`">{{ t(option.name) }}</label>
        <p
          :id="`${uid}-${option.value}-hint`"
          class="field-hint"
        >
          {{ t(option.hint) }}
        </p>
      </div>
      <p
        v-if="form.fieldError('preset')"
        :id="`${uid}-preset-error`"
        class="field-error"
        data-testid="field-error"
      >
        {{ form.fieldError('preset') }}
      </p>
    </fieldset>
    <FormField
      :id="`${uid}-days`"
      :label="t('tokens.expires')"
      :error="form.fieldError('expires_in_days')"
    >
      <template #default="{ describedBy }">
        <select
          :id="`${uid}-days`"
          v-model.number="days"
          :aria-invalid="form.fieldError('expires_in_days') ? 'true' : undefined"
          :aria-describedby="describedBy"
          data-testid="token-expiry"
        >
          <option
            v-for="n in [30, 90, 365]"
            :key="n"
            :value="n"
          >
            {{ t('tokens.days', { n }) }}
          </option>
        </select>
      </template>
    </FormField>
  </RecordDialog>
</template>

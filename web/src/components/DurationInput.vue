<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatDuration, parseDuration } from '@/lib/duration'
import FormField from './FormField.vue'

const props = defineProps<{ id: string; label: string; error?: string }>()
const text = defineModel<string>({ required: true })
const { t } = useI18n()

const parsed = computed(() => (text.value.trim() === '' ? null : parseDuration(text.value)))
const preview = computed(() => (parsed.value?.ok ? `= ${formatDuration(parsed.value.minutes)}` : undefined))
const message = computed(() => props.error || (parsed.value && !parsed.value.ok ? t(`duration.${parsed.value.reason}`) : ''))

// A valid value is rewritten the way the list shows it, so it can be checked at a glance.
function onBlur() {
  if (parsed.value?.ok) text.value = formatDuration(parsed.value.minutes)
}
</script>

<template>
  <FormField
    :id="id"
    :label="label"
    :error="message"
    :hint="preview"
  >
    <template #default="{ describedBy }">
      <input
        :id="id"
        v-model="text"
        type="text"
        inputmode="decimal"
        autocomplete="off"
        :aria-invalid="message ? 'true' : undefined"
        :aria-describedby="describedBy"
        aria-required="true"
        data-testid="entry-duration"
        @blur="onBlur"
      >
    </template>
  </FormField>
</template>

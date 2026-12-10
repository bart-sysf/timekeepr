<script setup lang="ts">
import { ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalDialog } from '@/composables/useModalDialog'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import { stateLabel, type EntryKind } from '@/lib/entries'
import { entryText, parseQuantity, type WeekEntry } from '@/lib/week'

// The entries of one cell.
const props = defineProps<{
  open: boolean
  title: string
  kind: EntryKind
  entries: WeekEntry[]
  canChange: boolean
  canAdd: boolean
  error: string
  busy: boolean
}>()
const emit = defineEmits<{
  close: []
  edit: [entry: WeekEntry]
  remove: [entry: WeekEntry]
  add: [value: number, text: string, done: () => void]
  reset: []
}>()
const { t, locale } = useI18n()
const id = useId()
const { dialog, onClick } = useModalDialog(() => props.open, () => emit('close'))

const adding = ref(false)
const quantity = ref('')
const text = ref('')
const quantityError = ref('')
const textError = ref('')

function reset() {
  adding.value = false
  quantity.value = text.value = quantityError.value = textError.value = ''
  emit('reset')
}
watch(() => props.open, reset)

function submit() {
  if (props.busy) return
  const parsed = parseQuantity(props.kind, quantity.value)
  quantityError.value = parsed.ok ? '' : t(parsed.messageKey)
  textError.value = text.value.trim() ? '' : t('errors.required')
  if (parsed.ok && !textError.value) emit('add', parsed.value, text.value.trim(), reset)
}
const amount = (entry: WeekEntry) =>
  entry.kind === 'time' ? formatDuration(entry.duration_minutes) : t('routes.km', { value: formatKilometers(entry.distance_meters, locale.value) })
</script>

<template>
  <dialog
    ref="dialog"
    class="record-dialog week-cell-dialog"
    data-testid="week-cell-dialog"
    :aria-labelledby="`${id}-title`"
    @cancel.prevent="emit('close')"
    @click="onClick"
  >
    <div class="record-form">
      <h2 :id="`${id}-title`">
        {{ title }}
      </h2>
      <ul class="week-entries">
        <li
          v-for="entry in entries"
          :key="entry.id"
          data-testid="week-entry"
        >
          <strong>{{ amount(entry) }}</strong>{{ ' ' }}
          <span class="week-entry-text">
            <span>{{ entryText(entry) }}</span>{{ ' ' }}
            <span class="muted cell-sub">{{ stateLabel(entry, t) }}</span>
          </span>
          <span
            v-if="canChange && entry.processed_at === null"
            class="row-actions"
          >
            <button
              type="button"
              class="button button-secondary"
              data-testid="week-entry-edit"
              @click="emit('edit', entry)"
            >{{ t('actions.edit') }}</button>
            <button
              type="button"
              class="button button-secondary"
              data-testid="week-entry-delete"
              @click="emit('remove', entry)"
            >{{ t('entries.delete') }}</button>
          </span>
        </li>
      </ul>
      <form
        v-if="adding && canAdd"
        class="record-form"
        novalidate
        @submit.prevent="submit"
      >
        <div class="field">
          <label :for="`${id}-quantity`">{{ kind === 'time' ? t('entries.duration') : t('entries.distance') }}</label>
          <input
            :id="`${id}-quantity`"
            v-model="quantity"
            type="text"
            inputmode="decimal"
            autocomplete="off"
            data-testid="week-add-quantity"
            :aria-invalid="quantityError ? 'true' : undefined"
          >
          <p
            v-if="quantityError"
            class="field-error"
            role="alert"
          >
            {{ quantityError }}
          </p>
        </div>
        <div class="field">
          <label :for="`${id}-text`">{{ kind === 'time' ? t('entries.description') : t('entries.purpose') }}</label>
          <input
            :id="`${id}-text`"
            v-model="text"
            type="text"
            autocomplete="off"
            data-testid="week-add-text"
            :maxlength="kind === 'time' ? 2000 : 500"
            :aria-invalid="textError ? 'true' : undefined"
          >
          <p
            v-if="textError || error"
            class="field-error"
            role="alert"
          >
            {{ textError || error }}
          </p>
        </div>
        <div class="dialog-actions">
          <button
            type="submit"
            class="button"
            data-testid="week-add-save"
            :disabled="busy"
          >
            {{ t('actions.save') }}
          </button>
          <button
            type="button"
            class="button button-secondary"
            @click="reset"
          >
            {{ t('actions.cancel') }}
          </button>
        </div>
      </form>
      <div class="dialog-actions week-dialog-foot">
        <button
          v-if="canAdd && !adding"
          type="button"
          class="button button-secondary"
          data-testid="week-add-entry"
          @click="adding = true"
        >
          {{ t('week.addEntry') }}
        </button>
        <button
          type="button"
          class="button week-dialog-close"
          data-testid="week-list-close"
          @click="emit('close')"
        >
          {{ t('entries.close') }}
        </button>
      </div>
    </div>
  </dialog>
</template>

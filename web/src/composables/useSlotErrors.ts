import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { useFormState } from '@/composables/useFormState'
import { slotFor, type EntryForm, type EntryMode, type SlotErrors } from '@/lib/entryForm'

/**
 * Places the entry form's errors under their controls. A server error without a
 * control on screen becomes the alert, so none goes unseen.
 */
export function useSlotErrors(
  state: ReturnType<typeof useFormState>,
  local: () => SlotErrors,
  form: () => { kind: EntryMode; timing: EntryForm['timing']; showPerson: boolean },
) {
  const { t } = useI18n()
  const server = computed(() => {
    const errors: SlotErrors = {}
    let unplaced = false
    const { kind, timing, showPerson } = form()
    for (const [field, code] of Object.entries(state.fields.value)) {
      const slot = slotFor(field, code, kind, timing)
      if (slot && (slot !== 'user' || showPerson)) errors[slot] = state.fieldError(field)
      else unplaced = true
    }
    return { errors, unplaced }
  })
  const errors = computed<SlotErrors>(() => ({
    ...server.value.errors,
    ...Object.fromEntries(Object.entries(local()).map(([slot, key]) => [slot, t(key)])),
  }))
  const alert = computed(() => state.alertMessage.value || (server.value.unplaced ? t('errors.invalid') : ''))
  return { errors, alert }
}

import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Failure, FailureKind } from '@/lib/catalog'

const FIELD_KEYS: Record<string, string> = {
  taken: 'errors.taken',
  unavailable: 'errors.unavailable',
  invalid: 'errors.invalid',
  required: 'errors.required',
  exclusive: 'errors.exclusive',
  nonexistent: 'errors.nonexistent',
  not_after_start: 'errors.notAfterStart',
  range: 'errors.range',
  limit: 'tokens.limit',
}

/** Server errors of one write form: messages next to fields and one alert. */
export function useFormState() {
  const { t } = useI18n()
  const busy = ref(false)
  const fields = ref<Record<string, string>>({})
  const alertKind = ref<FailureKind | null>(null)
  const alertCode = ref('')

  function reset() {
    fields.value = {}
    alertKind.value = null
    alertCode.value = ''
  }

  function fail(failure: Failure) {
    fields.value = failure.fields
    alertKind.value = failure.kind === 'fields' ? null : failure.kind
    alertCode.value = failure.code
  }

  /** For buttons without a field of their own: every failure becomes the alert. */
  function failAction(failure: Failure) {
    fields.value = {}
    alertCode.value = failure.code
    // A stale active-project count is a stale record: offer Reload.
    alertKind.value = failure.kind === 'fields' ? 'error' : failure.code === 'customer_has_active_projects' ? 'conflict' : failure.kind
  }

  /**
   * The dictionary message for the first of these fields with a server error, or
   * ''. A registration prefixes its fields, such as `mileage.purpose`.
   */
  function fieldError(...names: string[]): string {
    const code = names.map((name) => fields.value[name]).find(Boolean)
    return code ? t(FIELD_KEYS[code] ?? 'errors.invalid') : ''
  }

  const alertMessage = computed(() => {
    switch (alertKind.value) {
      case 'conflict':
        return t('errors.versionConflict')
      case 'archived':
        return t('errors.orgArchived')
      case 'notfound':
      case 'error':
        if (alertCode.value === 'name_taken') return t('errors.taken')
        if (alertCode.value === 'entry_processed') return t('errors.entryProcessed')
        return alertCode.value === 'customer_archived' ? t('errors.customerArchived') : t('errors.generic')
      default:
        return ''
    }
  })

  return { busy, fields, alertKind, alertMessage, reset, fail, failAction, fieldError }
}

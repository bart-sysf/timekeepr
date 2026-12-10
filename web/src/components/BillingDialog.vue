<script setup lang="ts">
import { nextTick, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalDialog } from '@/composables/useModalDialog'
import type { StaleReason } from '@/lib/billing'
import { formatKilometers } from '@/lib/distance'
import { formatDuration } from '@/lib/duration'
import FormAlert from './FormAlert.vue'

const props = defineProps<{
  open: boolean
  action: 'process' | 'reopen'
  count: number
  minutes: number
  meters: number
  busy: boolean
  /** Set after the server refused the selection as stale. */
  stale: [StaleReason, number][] | null
  /** Why the last confirm failed. A toast alone is inert behind a modal dialog. */
  alert: string
}>()
const emit = defineEmits<{ close: []; confirm: []; reload: [] }>()
const { t, n, locale } = useI18n()
const titleId = useId()

function close() {
  if (!props.busy) emit('close')
}
const { dialog, onClick } = useModalDialog(() => props.open, close)

// The confirm button that had focus is gone in the stale state.
const staleClose = ref<HTMLButtonElement>()
watch(
  () => props.stale,
  async (stale) => {
    if (!stale) return
    await nextTick()
    staleClose.value?.focus()
  },
)
</script>

<template>
  <dialog
    ref="dialog"
    class="record-dialog"
    :aria-labelledby="titleId"
    data-testid="billing-dialog"
    @cancel.prevent="close"
    @keydown.esc="busy && $event.preventDefault()"
    @click="onClick"
  >
    <div
      v-if="stale"
      class="record-form"
      data-testid="billing-stale"
    >
      <h2 :id="titleId">
        {{ t('billing.staleTitle') }}
      </h2>
      <p
        class="form-alert"
        role="alert"
      >
        {{ t('billing.staleBody') }}
      </p>
      <ul class="billing-reasons">
        <li
          v-for="[reason, total] in stale"
          :key="reason"
        >
          {{ t(`billing.reason.${reason}`, { n: n(total, 'decimal') }) }}
        </li>
      </ul>
      <div class="dialog-actions">
        <button
          ref="staleClose"
          type="button"
          class="button button-secondary"
          data-testid="billing-stale-close"
          @click="close"
        >
          {{ t('entries.close') }}
        </button>
        <button
          type="button"
          class="button"
          data-testid="billing-stale-reload"
          @click="emit('reload')"
        >
          {{ t('actions.reload') }}
        </button>
      </div>
    </div>
    <div
      v-else
      class="record-form"
    >
      <h2 :id="titleId">
        {{ t(action === 'process' ? 'billing.confirmProcessTitle' : 'billing.confirmReopenTitle', { n: n(count, 'decimal') }, count) }}
      </h2>
      <p>{{ t('week.sumLine', { hours: formatDuration(minutes), km: formatKilometers(meters, locale) }) }}</p>
      <p class="muted">
        {{ t(action === 'process' ? 'billing.confirmProcessBody' : 'billing.confirmReopenBody') }}
      </p>
      <FormAlert :message="alert" />
      <div class="dialog-actions">
        <button
          type="button"
          class="button button-secondary"
          data-testid="billing-cancel"
          :disabled="busy"
          @click="close"
        >
          {{ t('actions.cancel') }}
        </button>
        <button
          type="button"
          class="button"
          data-testid="billing-confirm"
          :disabled="busy"
          @click="emit('confirm')"
        >
          {{ action === 'process' ? t('billing.markProcessed') : t('billing.reopen') }}
        </button>
      </div>
    </div>
  </dialog>
</template>

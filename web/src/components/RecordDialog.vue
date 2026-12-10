<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalDialog } from '@/composables/useModalDialog'
import FormAlert from './FormAlert.vue'

const props = defineProps<{
  open: boolean
  title: string
  submitLabel?: string
  busy?: boolean
  alert?: string
  conflict?: boolean
}>()
const emit = defineEmits<{ close: []; submit: []; reload: [] }>()
const { t } = useI18n()
const titleId = useId()
const { dialog, onClick } = useModalDialog(() => props.open, () => emit('close'))
</script>

<template>
  <dialog
    ref="dialog"
    class="record-dialog"
    :aria-labelledby="titleId"
    @cancel.prevent="emit('close')"
    @click="onClick"
  >
    <form
      class="record-form"
      novalidate
      @submit.prevent="emit('submit')"
    >
      <h2 :id="titleId">
        {{ title }}
      </h2>
      <slot />
      <FormAlert
        :message="alert ?? ''"
        :reloadable="conflict"
        @reload="emit('reload')"
      />
      <div class="dialog-actions">
        <button
          type="submit"
          class="button"
          data-testid="dialog-submit"
          :disabled="busy"
        >
          {{ submitLabel ?? t('actions.save') }}
        </button>
        <button
          type="button"
          class="button button-secondary"
          data-testid="dialog-cancel"
          @click="emit('close')"
        >
          {{ t('actions.cancel') }}
        </button>
      </div>
    </form>
  </dialog>
</template>

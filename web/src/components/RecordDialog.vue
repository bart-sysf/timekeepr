<script setup lang="ts">
import { nextTick, onMounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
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
const dialog = ref<HTMLDialogElement>()
const titleId = useId()
let trigger: HTMLElement | null = null

async function sync(open: boolean) {
  const el = dialog.value
  if (!el) return
  if (open && !el.open) {
    trigger = document.activeElement instanceof HTMLElement ? document.activeElement : null
    if (typeof el.showModal === 'function') el.showModal()
    else el.setAttribute('open', '')
    await nextTick()
    el.querySelector<HTMLElement>('input:not([type=hidden]), select, textarea')?.focus()
  } else if (!open && el.open) {
    if (typeof el.close === 'function') el.close()
    else el.removeAttribute('open')
    trigger?.focus()
    trigger = null
  }
}

watch(() => props.open, (open) => void sync(open), { flush: 'post' })
onMounted(() => void sync(props.open))

// Escape and a click on the backdrop ask the owner to close; it decides.
function onClick(event: MouseEvent) {
  if (event.target === dialog.value) emit('close')
}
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

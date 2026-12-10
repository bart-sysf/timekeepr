<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'

// Shows a new secret once. Unlike a record dialog, a backdrop click does
// nothing: only Done or Escape close it, so the secret is not lost by accident.
const props = defineProps<{ secret: string }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const titleId = useId()
const dialog = ref<HTMLDialogElement>()
const input = ref<HTMLInputElement>()
const copied = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined

function select() {
  input.value?.focus()
  input.value?.select()
}

async function copy() {
  try {
    // Missing on plain HTTP: the clipboard needs a secure context.
    await navigator.clipboard.writeText(props.secret)
  } catch {
    select()
    return
  }
  copied.value = true
  clearTimeout(timer)
  timer = setTimeout(() => (copied.value = false), 2000)
}

onMounted(() => {
  const el = dialog.value
  if (typeof el?.showModal === 'function') el.showModal()
  else el?.setAttribute('open', '')
  select()
})
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <dialog
    ref="dialog"
    class="record-dialog token-secret-dialog"
    :aria-labelledby="titleId"
    @cancel.prevent="emit('close')"
    @close="emit('close')"
  >
    <div class="record-form">
      <h2 :id="titleId">
        {{ t('tokens.new') }}
      </h2>
      <p
        class="token-warning"
        role="alert"
      >
        {{ t('tokens.secretWarning') }}
      </p>
      <div class="field token-secret-field">
        <input
          ref="input"
          type="text"
          readonly
          spellcheck="false"
          :value="secret"
          :aria-label="t('tokens.hint')"
          data-testid="token-secret"
          @focus="input?.select()"
        >
        <button
          type="button"
          class="button button-secondary"
          data-testid="token-copy"
          @click="copy"
        >
          <span aria-live="polite">{{ copied ? t('tokens.copied') : t('tokens.copy') }}</span>
        </button>
      </div>
      <div class="dialog-actions">
        <button
          type="button"
          class="button"
          data-testid="token-done"
          @click="emit('close')"
        >
          {{ t('tokens.done') }}
        </button>
      </div>
    </div>
  </dialog>
</template>

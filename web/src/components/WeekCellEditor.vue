<script setup lang="ts">
import { onMounted, ref, useId } from 'vue'
import type { Editing } from '@/lib/week'

const props = defineProps<{ editing: Editing; label: string }>()
const emit = defineEmits<{ text: [value: string]; commit: [move: number]; cancel: []; blur: [] }>()
const input = ref<HTMLInputElement>()
const errorId = useId()

onMounted(() => {
  const el = input.value
  if (!el) return
  el.focus()
  if (props.editing.select) el.select()
  else el.setSelectionRange(el.value.length, el.value.length)
})

function keydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.preventDefault()
    emit('cancel')
  } else if (!props.editing.prompt && (event.key === 'Enter' || event.key === 'Tab')) {
    event.preventDefault()
    emit('commit', event.key === 'Tab' && event.shiftKey ? -1 : 1)
  }
}
// The prompt takes focus while the editor stays, showing what was typed.
const blur = () => {
  if (!props.editing.prompt) emit('blur')
}
</script>

<template>
  <input
    ref="input"
    class="week-input"
    type="text"
    inputmode="decimal"
    enterkeyhint="done"
    autocomplete="off"
    data-testid="week-editor"
    :value="editing.text"
    :readonly="editing.prompt !== null"
    :aria-label="label"
    :aria-invalid="editing.error ? 'true' : undefined"
    :aria-describedby="editing.error ? errorId : undefined"
    @input="emit('text', ($event.target as HTMLInputElement).value)"
    @keydown="keydown"
    @blur="blur"
  >
  <p
    v-if="editing.error"
    :id="errorId"
    class="week-cell-error"
    role="alert"
  >
    {{ editing.error }}
  </p>
</template>

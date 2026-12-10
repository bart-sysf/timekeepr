<script setup lang="ts">
import { onMounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EntryKind } from '@/lib/entries'

defineProps<{ kind: EntryKind; summary: string; suggestions: string[]; error: string; busy: boolean }>()
const emit = defineEmits<{ save: [text: string]; cancel: [] }>()
const { t } = useI18n()
const id = useId()
const text = ref('')
const input = ref<HTMLInputElement>()
const root = ref<HTMLElement>()
onMounted(() => {
  input.value?.focus()
  // On a phone the buttons would otherwise open below the fold.
  root.value?.scrollIntoView?.({ block: 'nearest' })
})
</script>

<template>
  <div
    ref="root"
    class="week-prompt"
    role="dialog"
    data-testid="week-prompt"
    :aria-label="kind === 'time' ? t('entries.description') : t('entries.purpose')"
    @keydown.esc.prevent.stop="emit('cancel')"
    @keydown.stop
  >
    <form
      novalidate
      @submit.prevent="emit('save', text)"
    >
      <div class="field">
        <label :for="id">{{ kind === 'time' ? t('entries.description') : t('entries.purpose') }}</label>
        <input
          :id="id"
          ref="input"
          v-model="text"
          type="text"
          autocomplete="off"
          data-testid="week-prompt-input"
          :maxlength="kind === 'time' ? 2000 : 500"
          :placeholder="t('week.descriptionPlaceholder')"
          :list="`${id}-list`"
          :aria-invalid="error ? 'true' : undefined"
          :aria-describedby="error ? `${id}-error` : undefined"
        >
        <datalist :id="`${id}-list`">
          <option
            v-for="suggestion in suggestions"
            :key="suggestion"
            :value="suggestion"
          />
        </datalist>
        <p
          v-if="error"
          :id="`${id}-error`"
          class="field-error"
          role="alert"
        >
          {{ error }}
        </p>
      </div>
      <p class="muted week-prompt-summary">
        {{ summary }}
      </p>
      <div class="week-prompt-actions">
        <span class="muted week-prompt-keys">{{ t('week.promptKeys') }}</span>
        <button
          type="button"
          class="button button-secondary"
          data-testid="week-prompt-cancel"
          :disabled="busy"
          @click="emit('cancel')"
        >
          {{ t('actions.cancel') }}
        </button>
        <button
          type="submit"
          class="button"
          data-testid="week-prompt-save"
          :disabled="busy"
        >
          {{ t('actions.save') }}
        </button>
      </div>
    </form>
  </div>
</template>

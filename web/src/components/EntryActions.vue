<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDisclosure } from '@/composables/useDisclosure'
import type { Entry } from '@/lib/entries'

export type EntryAction = 'edit' | 'duplicate' | 'remove' | 'history' | 'route'

const props = defineProps<{ entry: Entry; readOnly: boolean; label: string }>()
const emit = defineEmits<{ act: [action: EntryAction] }>()
const { t } = useI18n()
const menu = ref<HTMLDetailsElement>()
const { close, onToggle, onFocusOut } = useDisclosure(menu)
const locked = computed(() => props.entry.state === 'processed')

const actions = computed(() => {
  const list: { id: EntryAction; label: string }[] = []
  if (!props.readOnly) {
    if (!locked.value) list.push({ id: 'edit', label: t('actions.edit') })
    list.push({ id: 'duplicate', label: t('entries.duplicate') })
    if (!locked.value) list.push({ id: 'remove', label: t('entries.delete') })
  }
  list.push({ id: 'history', label: t('entries.history') })
  if (!props.readOnly && props.entry.kind === 'mileage') list.push({ id: 'route', label: t('entries.saveAsRoute') })
  return list
})

// The summary takes focus first, so a dialog gives it back there when it closes.
function act(action: EntryAction) {
  close(true)
  emit('act', action)
}
</script>

<template>
  <details
    ref="menu"
    class="row-menu"
    data-testid="entry-actions"
    @toggle="onToggle"
    @keydown.esc="close(true)"
    @focusout="onFocusOut"
  >
    <summary :aria-label="label">
      {{ t('entries.actions') }}
    </summary>
    <div class="row-menu-panel">
      <button
        v-for="action in actions"
        :key="action.id"
        type="button"
        :data-testid="`action-${action.id}`"
        @click="act(action.id)"
      >
        {{ action.label }}
      </button>
      <p
        v-if="locked && !readOnly"
        class="muted"
        data-testid="processed-note"
      >
        {{ t('entries.processedLocked') }}
      </p>
    </div>
  </details>
</template>

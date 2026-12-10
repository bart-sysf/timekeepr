<script setup lang="ts">
import { ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalDialog } from '@/composables/useModalDialog'
import { history, type Entry, type HistoryItem } from '@/lib/entries'
import type { EntryOptions } from '@/lib/entryOptions'
import { changeLines } from '@/lib/historyText'
import type { Organization } from '@/lib/session'

const props = defineProps<{ entry: Entry | null; org: Organization; options: EntryOptions }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const titleId = useId()
const { dialog, onClick } = useModalDialog(() => props.entry !== null, () => emit('close'))
const items = ref<HistoryItem[]>([])
const state = ref<'loading' | 'ready' | 'error'>('loading')
let latest = 0

watch(
  () => props.entry,
  async (entry) => {
    if (!entry) return
    const request = ++latest
    state.value = 'loading'
    items.value = []
    const result = await history(props.org.id, entry.kind, entry.id)
    if (request !== latest) return
    if (result.ok) items.value = result.data.items
    state.value = result.ok ? 'ready' : 'error'
  },
  { immediate: true },
)

const ACTIONS = {
  created: 'entries.actionCreated',
  updated: 'entries.actionUpdated',
  deleted: 'entries.actionDeleted',
  restored: 'entries.actionRestored',
  processed: 'entries.actionProcessed',
  reopened: 'entries.actionReopened',
} as const
const when = (at: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(at))
const actor = (item: HistoryItem) => item.actor.display_name ?? t('entries.operator')
const lines = (item: HistoryItem) => (item.action === 'updated' ? changeLines(item.changes, props.options, t, locale.value) : [])
</script>

<template>
  <dialog
    ref="dialog"
    class="record-dialog history-dialog"
    :aria-labelledby="titleId"
    data-testid="history-dialog"
    @cancel.prevent="emit('close')"
    @click="onClick"
  >
    <div class="record-form">
      <h2 :id="titleId">
        {{ t('entries.history') }}
      </h2>
      <p
        v-if="state === 'loading'"
        class="muted"
      >
        {{ t('catalog.loading') }}
      </p>
      <p
        v-else-if="state === 'error'"
        class="form-alert"
        role="alert"
      >
        {{ t('catalog.loadError') }}
      </p>
      <ol
        v-else
        class="history-list"
      >
        <li
          v-for="(item, index) in items"
          :key="index"
          data-testid="history-item"
        >
          <p class="history-head">
            <strong>{{ t(ACTIONS[item.action]) }}</strong>
            <span class="muted">{{ when(item.occurred_at) }} · {{ actor(item) }}</span>
          </p>
          <ul v-if="lines(item).length">
            <li
              v-for="line in lines(item)"
              :key="line"
              data-testid="history-line"
            >
              {{ line }}
            </li>
          </ul>
        </li>
      </ol>
      <div class="dialog-actions">
        <button
          type="button"
          class="button button-secondary"
          data-testid="history-close"
          @click="emit('close')"
        >
          {{ t('entries.close') }}
        </button>
      </div>
    </div>
  </dialog>
</template>

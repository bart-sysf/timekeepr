<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { archiveRecord, getRecord, listAll, restoreRecord, type WorkType } from '@/lib/catalog'
import type { Organization } from '@/lib/session'
import ArchivedBadge from './ArchivedBadge.vue'
import FormAlert from './FormAlert.vue'
import WorkTypeDialog from './WorkTypeDialog.vue'

const props = defineProps<{ org: Organization }>()
const { t } = useI18n()
const items = ref<WorkType[]>([])
const state = ref<'loading' | 'ready' | 'error'>('loading')
const dialog = ref<{ open: boolean; record?: WorkType }>({ open: false })
const action = useFormState()

async function load() {
  state.value = 'loading'
  action.reset()
  const result = await listAll<WorkType>(props.org.id, 'work-types', { status: 'all' })
  if (result.ok) items.value = result.data
  state.value = result.ok ? 'ready' : 'error'
}
watch(() => props.org.id, load, { immediate: true })

function saved() {
  dialog.value = { open: false }
  void load()
}

async function reloadRecord() {
  const current = dialog.value.record
  if (!current) return
  const result = await getRecord<WorkType>(props.org.id, 'work-types', current.id)
  if (result.ok) dialog.value = { open: true, record: result.data }
}

async function toggle(workType: WorkType) {
  action.reset()
  const run = workType.archived ? restoreRecord<WorkType> : archiveRecord<WorkType>
  const result = await run(props.org.id, 'work-types', workType.id, workType.version)
  if (result.ok) await load()
  else action.failAction(result)
}
</script>

<template>
  <section
    class="wide"
    data-testid="work-types-section"
  >
    <div class="page-head sub">
      <h2>{{ t('workTypes.title') }}</h2>
      <button
        type="button"
        class="button"
        data-testid="new-work-type"
        :disabled="org.archived"
        @click="dialog = { open: true }"
      >
        {{ t('workTypes.new') }}
      </button>
    </div>
    <FormAlert
      :message="action.alertMessage.value"
      :reloadable="action.alertKind.value === 'conflict'"
      @reload="load"
    />
    <p
      v-if="state === 'error'"
      class="form-alert"
      role="alert"
    >
      {{ t('catalog.loadError') }}
    </p>
    <p
      v-else-if="state === 'ready' && items.length === 0"
      class="muted empty"
      data-testid="work-types-empty"
    >
      {{ t('workTypes.empty') }}
    </p>
    <table
      v-else-if="state === 'ready'"
      class="records"
      data-testid="work-types-table"
    >
      <thead>
        <tr>
          <th scope="col">
            {{ t('workTypes.name') }}
          </th>
          <th scope="col">
            {{ t('workTypes.description') }}
          </th>
          <th scope="col">
            <span class="sr-only">{{ t('catalog.name') }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="workType in items"
          :key="workType.id"
        >
          <td :data-label="t('workTypes.name')">
            {{ workType.name }}
            <ArchivedBadge v-if="workType.archived" />
          </td>
          <td :data-label="t('workTypes.description')">
            {{ workType.description }}
          </td>
          <td class="row-actions">
            <button
              v-if="!workType.archived"
              type="button"
              class="button button-secondary"
              :disabled="org.archived"
              @click="dialog = { open: true, record: workType }"
            >
              {{ t('actions.edit') }}
            </button>
            <button
              type="button"
              class="button button-secondary"
              :disabled="org.archived"
              @click="toggle(workType)"
            >
              {{ workType.archived ? t('actions.restore') : t('actions.archive') }}
            </button>
          </td>
        </tr>
      </tbody>
    </table>
    <WorkTypeDialog
      :open="dialog.open"
      :org="org"
      :work-type="dialog.record"
      @close="dialog = { open: false }"
      @saved="saved"
      @reload="reloadRecord"
    />
  </section>
</template>

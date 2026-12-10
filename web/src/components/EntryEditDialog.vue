<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { focusProblem, useSlotErrors } from '@/composables/useSlotErrors'
import type { RulesCache } from '@/composables/useWorkTypeRules'
import { getEntry, updateEntry, type Entry } from '@/lib/entries'
import { emptyForm, formFromEntry, localErrors, patchBody, type EntryForm, type SlotErrors } from '@/lib/entryForm'
import { showsPerson, type EntryOptions } from '@/lib/entryOptions'
import type { Organization } from '@/lib/session'
import EntryFields from './EntryFields.vue'
import RecordDialog from './RecordDialog.vue'

const props = defineProps<{ entry: Entry | null; org: Organization; options: EntryOptions; rules: RulesCache }>()
const emit = defineEmits<{ close: []; saved: []; stale: [] }>()
const { t, locale } = useI18n()
const state = useFormState()
const current = ref<Entry>()
const form = ref<EntryForm>(emptyForm())
const local = ref<SlotErrors>({})
let before: EntryForm = emptyForm()
const fields = ref<InstanceType<typeof EntryFields>>()
const focusDialog = () => void focusProblem((fields.value?.$el as Element | undefined)?.closest('dialog'))

function load(entry: Entry) {
  current.value = entry
  before = formFromEntry(entry, locale.value)
  form.value = { ...before }
  local.value = {}
  state.reset()
}
watch(() => props.entry, (entry) => entry && load(entry), { immediate: true })

const { errors, alert } = useSlotErrors(
  state,
  () => local.value,
  () => ({ kind: current.value?.kind ?? 'time', timing: form.value.timing, showPerson: showsPerson(props.options.members) }),
)

async function submit() {
  const entry = current.value
  if (!entry || state.busy.value) return
  state.reset()
  local.value = localErrors(entry.kind, form.value, { showPerson: showsPerson(props.options.members) })
  if (Object.keys(local.value).length > 0) {
    focusDialog()
    return
  }
  const patch = patchBody(entry.kind, before, form.value)
  if (Object.keys(patch).length === 0) {
    emit('close')
    return
  }
  state.busy.value = true
  const result = await updateEntry(props.org.id, entry.kind, entry.id, entry.version, patch)
  state.busy.value = false
  if (result.ok) {
    emit('saved')
    return
  }
  state.fail(result)
  if (result.status === 422) focusDialog()
  if (result.status === 409 || result.status === 422) void props.rules.refresh(props.org.id, form.value.projectId)
}

/** After a conflict: the stored entry replaces what was typed. */
async function reload() {
  const entry = current.value
  if (!entry) return
  const result = await getEntry(props.org.id, entry.kind, entry.id)
  if (result.ok) load(result.data)
  else state.failAction(result)
  emit('stale')
}
</script>

<template>
  <RecordDialog
    :open="entry !== null"
    :title="current?.kind === 'mileage' ? t('entries.editMileage') : t('entries.editTime')"
    :busy="state.busy.value"
    :alert="alert"
    :conflict="state.alertKind.value === 'conflict'"
    @close="emit('close')"
    @submit="submit"
    @reload="reload"
  >
    <EntryFields
      v-if="entry && current"
      ref="fields"
      v-model:model="form"
      :org="org"
      :mode="current.kind"
      :errors="errors"
      :options="options"
      :rules="rules"
      :current="current"
    />
  </RecordDialog>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { useWide } from '@/composables/useWide'
import type { RulesCache } from '@/composables/useWorkTypeRules'
import { createMileage, createTime, idempotencyKeys, register, type Entry } from '@/lib/entries'
import { emptyForm, formFromEntry, localErrors, mileageBody, slotFor, timeBody, todayIn, type EntryForm, type EntryMode, type SlotErrors } from '@/lib/entryForm'
import type { EntryOptions } from '@/lib/entryOptions'
import { readLastEntry, writeLastEntry } from '@/lib/lastEntry'
import { session, type Organization } from '@/lib/session'
import { showToast } from '@/lib/toast'
import EntryFields from './EntryFields.vue'
import FormAlert from './FormAlert.vue'

const props = defineProps<{ org: Organization; options: EntryOptions; rules: RulesCache }>()
const emit = defineEmits<{ saved: [] }>()
const { t, locale } = useI18n()
const uid = useId()
const MODES: { value: EntryMode; label: string }[] = [
  { value: 'time', label: 'entries.modeTime' },
  { value: 'mileage', label: 'entries.modeMileage' },
  { value: 'both', label: 'entries.modeBoth' },
]

const userId = session.me?.id ?? ''
const activeProject = (id: string) => (props.options.projects.some((p) => p.id === id && !p.archived) ? id : '')
const activeWorkType = (id: string) => (props.options.workTypes.some((w) => w.id === id && !w.archived) ? id : '')

function initial(): EntryForm {
  const last = readLastEntry(userId, props.org.id)
  return emptyForm({
    date: todayIn(props.org.timezone),
    userId,
    projectId: activeProject(last.project_id),
    workTypeId: activeWorkType(last.work_type_id),
  })
}

const wide = useWide()
const opened = ref(false)
const mode = ref<EntryMode>('time')
const form = ref(initial())
const state = useFormState()
const local = ref<SlotErrors>({})
const keys = idempotencyKeys()
const root = ref<HTMLElement>()

// In "both" mode the purpose is the description until someone writes their own.
watch([mode, () => form.value.description], () => {
  if (mode.value === 'both' && !form.value.purposeTouched) form.value.purpose = form.value.description
})

const server = computed(() => {
  const errors: SlotErrors = {}
  let unplaced = false
  for (const [field, code] of Object.entries(state.fields.value)) {
    const slot = slotFor(field, code, mode.value, form.value.timing)
    if (slot) errors[slot] = state.fieldError(field)
    else unplaced = true
  }
  return { errors, unplaced }
})
const errors = computed<SlotErrors>(() => ({
  ...server.value.errors,
  ...Object.fromEntries(Object.entries(local.value).map(([slot, key]) => [slot, t(key)])),
}))
const alert = computed(() => state.alertMessage.value || (server.value.unplaced ? t('errors.invalid') : ''))

async function focusFirst(selector: string) {
  await nextTick()
  root.value?.querySelector<HTMLElement>(selector)?.focus()
}
/** The field to fill next. */
function focusEntry() {
  if (mode.value === 'mileage') return focusFirst('[data-testid="entry-route"]')
  return focusFirst(form.value.timing === 'duration' ? '[data-testid="entry-duration"]' : '[data-testid="entry-start"]')
}

function expand() {
  opened.value = true
  void focusFirst('[data-testid="entry-date"]')
}

async function submit() {
  if (state.busy.value) return
  state.reset()
  local.value = localErrors(mode.value, form.value)
  if (Object.keys(local.value).length > 0) {
    void focusFirst('[aria-invalid="true"]')
    return
  }
  state.busy.value = true
  const sent = mode.value
  const { projectId, workTypeId } = form.value
  const result = await send(sent)
  state.busy.value = false
  if (!result.ok) {
    state.fail(result)
    if (result.status === 409 || result.status === 422) void props.rules.refresh(props.org.id, projectId)
    return
  }
  keys.reset()
  writeLastEntry(userId, props.org.id, sent === 'mileage' ? { project_id: projectId } : { project_id: projectId, work_type_id: workTypeId })
  const { date, userId: person, timing } = form.value
  form.value = emptyForm({ date, userId: person, projectId, workTypeId: form.value.workTypeId, timing })
  showToast({ message: t('entries.saved') })
  emit('saved')
  void focusEntry()
}

function send(sent: EntryMode) {
  const orgId = props.org.id
  if (sent === 'time') {
    const body = timeBody(form.value)
    return createTime(orgId, body, keys.keyFor([orgId, sent, body]))
  }
  if (sent === 'mileage') {
    const body = mileageBody(form.value)
    return createMileage(orgId, body, keys.keyFor([orgId, sent, body]))
  }
  const body = { time: timeBody(form.value), mileage: mileageBody(form.value) }
  return register(orgId, body, keys.keyFor([orgId, sent, body]))
}

/** Duplicate: the entry's values for today. Nothing is saved until the person submits. */
function prefill(entry: Entry) {
  const next = formFromEntry(entry, locale.value)
  next.date = todayIn(props.org.timezone)
  const active = props.options.members.filter((m) => !m.disabled)
  if (!active.some((m) => m.id === next.userId)) next.userId = active.length > 1 ? '' : userId
  const projectId = activeProject(next.projectId)
  const workTypeId = activeWorkType(next.workTypeId)
  const keepOverride = projectId !== '' && (entry.kind === 'mileage' || workTypeId !== '')
  next.projectId = projectId
  next.workTypeId = entry.kind === 'time' ? workTypeId : activeWorkType(readLastEntry(userId, props.org.id).work_type_id)
  if (!keepOverride) {
    next.timeBillable = ''
    next.mileageBillable = ''
  }
  state.reset()
  local.value = {}
  mode.value = entry.kind
  form.value = next
  opened.value = true
  void focusEntry().then(() => root.value?.scrollIntoView?.({ block: 'nearest' }))
}

defineExpose({ prefill })
</script>

<template>
  <section
    ref="root"
    class="wide entry-panel"
    data-testid="quick-entry"
  >
    <button
      v-if="!wide && !opened"
      type="button"
      class="button entry-new"
      data-testid="new-entry"
      @click="expand"
    >
      {{ t('entries.new') }}
    </button>
    <form
      v-else
      class="entry-form"
      novalidate
      :aria-label="t('entries.new')"
      @submit.prevent="submit"
    >
      <fieldset class="segmented entry-mode">
        <legend class="sr-only">
          {{ t('entries.modeLabel') }}
        </legend>
        <div class="segmented-options">
          <template
            v-for="option in MODES"
            :key="option.value"
          >
            <input
              :id="`${uid}-${option.value}`"
              v-model="mode"
              type="radio"
              :name="`${uid}-mode`"
              :value="option.value"
              :data-testid="`mode-${option.value}`"
            >
            <label :for="`${uid}-${option.value}`">{{ t(option.label) }}</label>
          </template>
        </div>
      </fieldset>
      <EntryFields
        v-model:model="form"
        :org="org"
        :mode="mode"
        :errors="errors"
        :options="options"
        :rules="rules"
      >
        <template #actions>
          <button
            type="submit"
            class="button entry-save"
            data-testid="entry-save"
            :disabled="state.busy.value"
          >
            {{ t('actions.save') }}
          </button>
        </template>
      </EntryFields>
      <FormAlert :message="alert" />
    </form>
  </section>
</template>

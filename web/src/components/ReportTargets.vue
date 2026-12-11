<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Failure } from '@/lib/catalog'
import { formatDuration } from '@/lib/duration'
import type { Member } from '@/lib/entries'
import { memberLabel } from '@/lib/entryOptions'
import { FIRST_YEAR, LAST_YEAR, removeTarget, setTarget, type Target } from '@/lib/reports'
import { refreshOrganizations } from '@/lib/session'
import { showToast, toasts } from '@/lib/toast'
import TargetBar from './TargetBar.vue'

/** The most hours a year holds. */
const MAX_HOURS = 8784

export interface Scope {
  orgId: string
  year: number
}

/** `members` and `items` are null while they load; the year switcher stays usable. */
const props = defineProps<{ orgId: string; year: number; members: Member[] | null; items: Target[] | null; archived: boolean }>()
const emit = defineEmits<{ year: [year: number]; changed: [scope: Scope, userId: string, target: Target | null]; reload: [] }>()
const { t } = useI18n()
const uid = useId()
const root = ref<HTMLElement>()

/** Members whose target was removed here keep their row, former ones too, while it can be undone. */
const removed = ref(new Set<string>())
/** The undo toast of each of those removals. */
const undoToasts = new Map<string, number>()
watch(toasts, (shown) => {
  for (const [userId, id] of undoToasts) {
    if (shown.some((item) => item.id === id)) continue
    undoToasts.delete(userId)
    removed.value.delete(userId)
  }
})

const rows = computed(() => {
  if (!props.members || !props.items) return null
  const targets = new Map(props.items.map((item) => [item.user.id, item]))
  return props.members
    .filter((member) => !member.removed || targets.has(member.id) || removed.value.has(member.id))
    .sort((a, b) => a.display_name.localeCompare(b.display_name) || a.id.localeCompare(b.id))
    .map((member) => ({ member, name: member.removed ? member.display_name : memberLabel(member, t), target: targets.get(member.id) }))
})

const editing = ref<string | null>(null)
const input = ref('')
const invalid = ref(false)
const busy = ref(false)

watch(
  () => [props.orgId, props.year],
  () => removed.value.clear(),
)
watch(
  () => [props.orgId, props.year, props.archived],
  () => (editing.value = null),
)

const previous = ref<HTMLButtonElement>()
const next = ref<HTMLButtonElement>()
/** At either end the pressed button gets disabled, so the other one takes the focus. */
function step(by: -1 | 1) {
  const year = props.year + by
  if (year === FIRST_YEAR) next.value?.focus()
  if (year === LAST_YEAR) previous.value?.focus()
  emit('year', year)
}

async function focus(userId: string, testId: string) {
  await nextTick()
  root.value?.querySelector<HTMLElement>(`tr[data-user="${userId}"] [data-testid="${testId}"]`)?.focus()
}

function edit(userId: string, target: Target | undefined) {
  editing.value = userId
  input.value = target ? String(Math.round(target.target_minutes / 60)) : ''
  invalid.value = false
  void focus(userId, 'reports-target-input')
}

function cancel(userId: string) {
  editing.value = null
  void focus(userId, 'reports-target-edit')
}

async function refused(failure: Failure) {
  if (failure.kind === 'archived') {
    showToast({ message: t('errors.orgArchived') })
    await refreshOrganizations()
  } else if (failure.status === 404) {
    const row = editing.value
    editing.value = null
    if (row) void focus(row, 'reports-target-edit')
    emit('reload')
  } else {
    showToast({ message: t('errors.generic') })
  }
}

async function put(scope: Scope, userId: string, minutes: number): Promise<boolean> {
  const result = await setTarget(scope.orgId, userId, scope.year, minutes)
  if (!result.ok) {
    await refused(result)
    return false
  }
  emit('changed', scope, userId, result.data)
  return true
}

async function save(userId: string) {
  const text = input.value.trim()
  const hours = Number(text)
  invalid.value = !/^\d{1,4}$/.test(text) || hours < 1 || hours > MAX_HOURS
  if (invalid.value || busy.value) return
  busy.value = true
  const saved = await put({ orgId: props.orgId, year: props.year }, userId, hours * 60)
  busy.value = false
  if (!saved) return
  showToast({ message: t('reports.targets.saved') })
  if (editing.value === userId) cancel(userId)
}

async function remove(target: Target) {
  if (busy.value) return
  const scope = { orgId: props.orgId, year: props.year }
  const userId = target.user.id
  busy.value = true
  const result = await removeTarget(scope.orgId, userId, scope.year)
  busy.value = false
  if (!result.ok) return refused(result)
  removed.value.add(userId)
  emit('changed', scope, userId, null)
  const toastId = showToast({ message: t('reports.targets.removed'), action: { label: t('reports.targets.undo'), run: () => void put(scope, userId, target.target_minutes) } })
  undoToasts.set(userId, toastId)
  // The button that was pressed is gone.
  void focus(userId, 'reports-target-edit')
}
</script>

<template>
  <div
    ref="root"
    class="report-targets"
  >
    <div class="report-toolbar">
      <div
        class="report-year"
        role="group"
        :aria-label="t('reports.targets.year')"
        data-testid="reports-year"
      >
        <button
          ref="previous"
          type="button"
          class="button button-secondary"
          :aria-label="t('reports.targets.previous')"
          :disabled="year <= FIRST_YEAR"
          data-testid="reports-year-prev"
          @click="step(-1)"
        >
          <svg
            viewBox="0 0 16 16"
            class="report-chevron"
            aria-hidden="true"
          ><path d="M10 3 5 8l5 5" /></svg>
        </button>
        <strong>{{ year }}</strong>
        <button
          ref="next"
          type="button"
          class="button button-secondary"
          :aria-label="t('reports.targets.next')"
          :disabled="year >= LAST_YEAR"
          data-testid="reports-year-next"
          @click="step(1)"
        >
          <svg
            viewBox="0 0 16 16"
            class="report-chevron"
            aria-hidden="true"
          ><path d="m6 3 5 5-5 5" /></svg>
        </button>
      </div>
      <p class="muted report-note">
        {{ t('reports.targets.note') }}
      </p>
    </div>
    <section
      v-if="rows"
      class="report-panel"
    >
      <table
        class="records report-table"
        data-testid="reports-targets"
      >
        <caption class="sr-only">
          {{ t('reports.targets.caption', { year }) }}
        </caption>
        <thead>
          <tr>
            <th scope="col">
              {{ t('reports.targets.person') }}
            </th>
            <th
              scope="col"
              class="num"
            >
              {{ t('reports.targets.target') }}
            </th>
            <th
              scope="col"
              class="num"
            >
              {{ t('reports.targets.actual') }}
            </th>
            <th
              scope="col"
              class="num"
            >
              {{ t('reports.targets.remaining') }}
            </th>
            <th scope="col">
              {{ t('reports.targets.progress') }}
            </th>
            <th
              v-if="!archived"
              scope="col"
            >
              <span class="sr-only">{{ t('reports.targets.actions') }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="{ member, name, target } in rows"
            :key="member.id"
            :data-user="member.id"
          >
            <th scope="row">
              {{ name }}
              <span
                v-if="member.removed"
                class="badge"
              >{{ t('reports.formerMember') }}</span>
            </th>
            <td
              class="num"
              :data-label="t('reports.targets.target')"
            >
              <span
                v-if="editing === member.id"
                class="report-target-edit"
              >
                <span>
                  <input
                    v-model="input"
                    type="text"
                    inputmode="numeric"
                    autocomplete="off"
                    :aria-label="t('reports.targets.input', { name: member.display_name })"
                    :aria-invalid="invalid ? 'true' : undefined"
                    :aria-describedby="invalid ? `${uid}-error` : undefined"
                    data-testid="reports-target-input"
                    @keydown.enter="save(member.id)"
                    @keydown.esc="cancel(member.id)"
                  >
                  {{ t('reports.targets.hoursSuffix') }}
                </span>
                <span
                  v-if="invalid"
                  :id="`${uid}-error`"
                  class="field-error"
                  data-testid="reports-target-error"
                >{{ t('reports.targets.invalid') }}</span>
              </span>
              <template v-else-if="target">
                {{ formatDuration(target.target_minutes) }}
              </template>
              <span
                v-else
                class="muted"
              >{{ t('reports.targets.none') }}</span>
            </td>
            <td
              class="num"
              :data-label="t('reports.targets.actual')"
            >
              {{ target ? formatDuration(target.actual_minutes) : '–' }}
            </td>
            <td
              class="num"
              :data-label="t('reports.targets.remaining')"
            >
              {{ target ? formatDuration(target.remaining_minutes) : '–' }}
            </td>
            <td :data-label="t('reports.targets.progress')">
              <TargetBar
                v-if="target"
                :bp="target.progress_bp"
              >
                <template v-if="target.progress_bp >= 10000">
                  {{ ` ${t('reports.targets.reached')}` }}
                </template>
              </TargetBar>
              <template v-else>
                –
              </template>
            </td>
            <td
              v-if="!archived"
              class="row-actions"
            >
              <template v-if="editing === member.id">
                <button
                  type="button"
                  class="button"
                  :disabled="busy"
                  data-testid="reports-target-save"
                  @click="save(member.id)"
                >
                  {{ t('reports.targets.save') }}
                </button>
                <button
                  type="button"
                  class="button button-secondary"
                  data-testid="reports-target-cancel"
                  @click="cancel(member.id)"
                >
                  {{ t('reports.targets.cancel') }}
                </button>
              </template>
              <template v-else>
                <button
                  type="button"
                  class="link-button"
                  :aria-label="t(target ? 'reports.targets.editFor' : 'reports.targets.setFor', { name: member.display_name })"
                  data-testid="reports-target-edit"
                  @click="edit(member.id, target)"
                >
                  {{ t(target ? 'reports.targets.edit' : 'reports.targets.set') }}
                </button>
                <button
                  v-if="target"
                  type="button"
                  class="link-button"
                  :aria-label="t('reports.targets.removeFor', { name: member.display_name })"
                  data-testid="reports-target-remove"
                  @click="remove(target)"
                >
                  {{ t('reports.targets.remove') }}
                </button>
              </template>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </div>
</template>

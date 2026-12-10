<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import ArchivedBadge from '@/components/ArchivedBadge.vue'
import BackLink from '@/components/BackLink.vue'
import FormAlert from '@/components/FormAlert.vue'
import FormField from '@/components/FormField.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import { useFormState } from '@/composables/useFormState'
import {
  archiveRecord,
  getRecord,
  getRules,
  listAll,
  restoreRecord,
  setRule,
  updateRecord,
  type Customer,
  type Project,
  type WorkTypeRules,
} from '@/lib/catalog'
import NotFoundView from './NotFoundView.vue'

const { t } = useI18n()
const route = useRoute()
const uid = useId()
const { org, checking } = useCurrentOrg()
const project = ref<Project>()
const rules = ref<WorkTypeRules>()
const customers = ref<Customer[]>([])
const state = ref<'loading' | 'ready' | 'notfound' | 'error'>('loading')
const form = useFormState()
const rulesForm = useFormState()
const saved = ref(false)
const rulesKey = ref(0)
const id = computed(() => String(route.params.id))

const name = ref('')
const notes = ref('')
const customerId = ref('')
const timeBillable = ref(true)
const mileageBillable = ref(true)

function fill(p: Project) {
  name.value = p.name
  notes.value = p.notes
  customerId.value = p.customer?.id ?? ''
  timeBillable.value = p.time_billable_default
  mileageBillable.value = p.mileage_billable_default
}

async function load() {
  if (!org.value) return
  state.value = 'loading'
  form.reset()
  rulesForm.reset()
  saved.value = false
  const [p, r, c] = await Promise.all([
    getRecord<Project>(org.value.id, 'projects', id.value),
    getRules(org.value.id, id.value),
    listAll<Customer>(org.value.id, 'customers', { status: 'active' }),
  ])
  if (!p.ok) state.value = p.kind === 'notfound' ? 'notfound' : 'error'
  else if (!r.ok || !c.ok) state.value = 'error'
  else {
    project.value = p.data
    rules.value = r.data
    customers.value = c.data
    fill(p.data)
    rulesKey.value++
    state.value = 'ready'
  }
}
// The component is reused between two projects, so follow the ID.
watch([() => org.value?.id, id], load, { immediate: true })

const readOnly = computed(() => !org.value || org.value.archived || !project.value || project.value.archived)
const defaultLabel = computed(() => (project.value?.time_billable_default ? t('rules.billable') : t('rules.notBillable')))

async function save() {
  if (!org.value || !project.value) return
  form.busy.value = true
  form.reset()
  saved.value = false
  const result = await updateRecord<Project>(org.value.id, 'projects', project.value.id, project.value.version, {
    name: name.value,
    notes: notes.value,
    customer_id: customerId.value || null,
    time_billable_default: timeBillable.value,
    mileage_billable_default: mileageBillable.value,
  })
  form.busy.value = false
  if (!result.ok) return form.fail(result)
  project.value = result.data
  fill(result.data)
  saved.value = true
  const again = await getRules(org.value.id, project.value.id)
  if (again.ok) rules.value = again.data
}

async function toggleArchived(archive: boolean) {
  if (!org.value || !project.value) return
  form.busy.value = true
  form.reset()
  const act = archive ? archiveRecord<Project> : restoreRecord<Project>
  const result = await act(org.value.id, 'projects', project.value.id, project.value.version)
  form.busy.value = false
  if (!result.ok) return form.failAction(result)
  await load()
}

async function onRule(workTypeId: string, value: string) {
  if (!org.value || !project.value) return
  rulesForm.reset()
  const billable = value === '' ? null : value === 'true'
  const result = await setRule(org.value.id, project.value.id, workTypeId, project.value.version, billable)
  if (result.ok) {
    rules.value = result.data
    project.value = { ...project.value, version: result.data.project_version }
  } else {
    rulesForm.fail(result)
    rulesKey.value++ // put the select back on the stored value
  }
}

function overrideValue(override: boolean | null): string {
  return override === null ? '' : String(override)
}
</script>

<template>
  <section
    v-if="org && state !== 'notfound'"
    class="wide"
  >
    <BackLink
      :slug="org.slug"
      list="projects"
    />
    <p
      v-if="state === 'error'"
      class="form-alert"
      role="alert"
    >
      {{ t('catalog.loadError') }}
    </p>
    <template v-else-if="state === 'ready' && project && rules">
      <div class="page-head">
        <h1>
          {{ project.name }}
          <ArchivedBadge v-if="project.archived" />
        </h1>
        <div class="actions">
          <button
            v-if="!project.archived"
            type="button"
            class="button button-secondary"
            data-testid="archive-project"
            :disabled="org.archived || form.busy.value"
            @click="toggleArchived(true)"
          >
            {{ t('actions.archive') }}
          </button>
          <button
            v-else
            type="button"
            class="button"
            data-testid="restore-project"
            :disabled="org.archived || form.busy.value"
            @click="toggleArchived(false)"
          >
            {{ t('actions.restore') }}
          </button>
        </div>
      </div>
      <p
        v-if="org.archived"
        class="muted"
      >
        {{ t('catalog.readOnlyArchivedOrg') }}
      </p>
      <FormAlert
        :message="form.alertMessage.value"
        :reloadable="form.alertKind.value === 'conflict'"
        @reload="load"
      />

      <dl
        v-if="project.archived"
        class="facts"
        data-testid="project-facts"
      >
        <dt>{{ t('projects.customer') }}</dt>
        <dd>{{ project.customer ? project.customer.name : t('projects.internal') }}</dd>
        <dt>{{ t('catalog.notes') }}</dt>
        <dd class="notes">
          {{ project.notes || t('catalog.none') }}
        </dd>
        <dt>{{ t('projects.timeColumn') }}</dt>
        <dd>{{ project.time_billable_default ? t('catalog.billable') : t('catalog.notBillable') }}</dd>
        <dt>{{ t('projects.mileageColumn') }}</dt>
        <dd>{{ project.mileage_billable_default ? t('catalog.billable') : t('catalog.notBillable') }}</dd>
      </dl>
      <form
        v-else
        class="record-form inline"
        novalidate
        data-testid="project-form"
        @submit.prevent="save"
      >
        <h2>{{ t('projects.details') }}</h2>
        <FormField
          :id="`${uid}-name`"
          :label="t('catalog.name')"
          :error="form.fieldError('name')"
        >
          <template #default="{ describedBy }">
            <input
              :id="`${uid}-name`"
              v-model="name"
              type="text"
              autocomplete="off"
              :disabled="readOnly"
              :aria-invalid="form.fieldError('name') ? 'true' : undefined"
              :aria-describedby="describedBy"
              data-testid="project-name"
            >
          </template>
        </FormField>
        <FormField
          :id="`${uid}-customer`"
          :label="t('projects.customer')"
          :error="form.fieldError('customer_id')"
        >
          <template #default="{ describedBy }">
            <select
              :id="`${uid}-customer`"
              v-model="customerId"
              :disabled="readOnly"
              :aria-describedby="describedBy"
              data-testid="project-customer"
            >
              <option value="">
                {{ t('projects.internalOption') }}
              </option>
              <option
                v-for="c in customers"
                :key="c.id"
                :value="c.id"
              >
                {{ c.name }}
              </option>
            </select>
          </template>
        </FormField>
        <FormField
          :id="`${uid}-notes`"
          :label="t('catalog.notes')"
          :error="form.fieldError('notes')"
        >
          <template #default="{ describedBy }">
            <textarea
              :id="`${uid}-notes`"
              v-model="notes"
              rows="3"
              :disabled="readOnly"
              :aria-describedby="describedBy"
            />
          </template>
        </FormField>
        <label class="check">
          <input
            v-model="timeBillable"
            type="checkbox"
            :disabled="readOnly"
            data-testid="project-time-default"
          >
          {{ t('projects.timeDefault') }}
        </label>
        <label class="check">
          <input
            v-model="mileageBillable"
            type="checkbox"
            :disabled="readOnly"
            data-testid="project-mileage-default"
          >
          {{ t('projects.mileageDefault') }}
        </label>
        <div class="dialog-actions">
          <button
            type="submit"
            class="button"
            data-testid="save-project"
            :disabled="readOnly || form.busy.value"
          >
            {{ t('actions.save') }}
          </button>
          <p
            v-if="saved"
            class="muted"
            role="status"
            data-testid="saved"
          >
            {{ t('projects.saved') }}
          </p>
        </div>
      </form>

      <div class="page-head sub">
        <h2>{{ t('projects.rulesTitle') }}</h2>
      </div>
      <p class="muted">
        {{ t('projects.rulesIntro') }}
      </p>
      <FormAlert
        :message="rulesForm.alertMessage.value"
        :reloadable="rulesForm.alertKind.value === 'conflict'"
        @reload="load"
      />
      <p
        v-if="rules.items.length === 0"
        class="muted empty"
      >
        {{ t('projects.noWorkTypes') }}
      </p>
      <table
        v-else
        :key="rulesKey"
        class="records"
        data-testid="rules-table"
      >
        <thead>
          <tr>
            <th scope="col">
              {{ t('projects.workType') }}
            </th>
            <th scope="col">
              {{ t('projects.billability') }}
            </th>
            <th scope="col">
              {{ t('projects.effective') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="item in rules.items"
            :key="item.work_type.id"
          >
            <td :data-label="t('projects.workType')">
              {{ item.work_type.name }}
              <ArchivedBadge v-if="item.work_type.archived" />
            </td>
            <td :data-label="t('projects.billability')">
              <select
                :aria-label="t('projects.billability') + ': ' + item.work_type.name"
                :value="overrideValue(item.override)"
                :disabled="org.archived || (project.archived || item.work_type.archived) && item.override === null"
                data-testid="rule-select"
                @change="onRule(item.work_type.id, ($event.target as HTMLSelectElement).value)"
              >
                <option value="">
                  {{ t('rules.projectDefault', { value: defaultLabel }) }}
                </option>
                <option
                  value="true"
                  :disabled="project.archived || item.work_type.archived"
                >
                  {{ t('rules.billable') }}
                </option>
                <option
                  value="false"
                  :disabled="project.archived || item.work_type.archived"
                >
                  {{ t('rules.notBillable') }}
                </option>
              </select>
            </td>
            <td
              :data-label="t('projects.effective')"
              data-testid="rule-effective"
            >
              {{ item.effective_billable ? t('rules.billable') : t('rules.notBillable') }}
            </td>
          </tr>
        </tbody>
      </table>
    </template>
  </section>
  <NotFoundView v-else-if="!checking || state === 'notfound'">
    <BackLink
      v-if="org"
      :slug="org.slug"
      list="projects"
    />
  </NotFoundView>
</template>

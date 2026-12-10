<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import ArchivedBadge from '@/components/ArchivedBadge.vue'
import BackLink from '@/components/BackLink.vue'
import CustomerDialog from '@/components/CustomerDialog.vue'
import FormAlert from '@/components/FormAlert.vue'
import ProjectDialog from '@/components/ProjectDialog.vue'
import RecordDialog from '@/components/RecordDialog.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import { useFormState } from '@/composables/useFormState'
import { archiveRecord, getRecord, listAll, restoreRecord, type Customer, type Project } from '@/lib/catalog'
import NotFoundView from './NotFoundView.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { org, checking } = useCurrentOrg()
const customer = ref<Customer>()
const projects = ref<Project[]>([])
const state = ref<'loading' | 'ready' | 'notfound' | 'error'>('loading')
const editing = ref(false)
const addingProject = ref(false)
const confirming = ref(false)
const action = useFormState()
const id = computed(() => String(route.params.id))

async function load() {
  if (!org.value) return
  state.value = 'loading'
  editing.value = false
  action.reset()
  const [c, p] = await Promise.all([
    getRecord<Customer>(org.value.id, 'customers', id.value),
    listAll<Project>(org.value.id, 'projects', { status: 'all', customer_id: id.value }),
  ])
  if (!c.ok) state.value = c.kind === 'notfound' ? 'notfound' : 'error'
  else if (!p.ok) state.value = 'error'
  else {
    customer.value = c.data
    projects.value = p.data
    state.value = 'ready'
  }
}
// The component is reused between two customers, so follow the ID.
watch([() => org.value?.id, id], load, { immediate: true })

/** Refetches the customer and its projects in place; an open edit form picks up the new values. */
async function refetch() {
  if (!org.value) return
  const [c, p] = await Promise.all([
    getRecord<Customer>(org.value.id, 'customers', id.value),
    listAll<Project>(org.value.id, 'projects', { status: 'all', customer_id: id.value }),
  ])
  if (c.ok && p.ok) {
    customer.value = c.data
    projects.value = p.data
  }
}

function saved(c: Customer) {
  editing.value = false
  customer.value = c
}

async function archive() {
  if (!org.value || !customer.value) return
  action.busy.value = true
  action.reset()
  const hasProjects = customer.value.active_project_count > 0
  const result = await archiveRecord<Customer>(org.value.id, 'customers', customer.value.id, customer.value.version, hasProjects ? { archive_projects: true } : {})
  action.busy.value = false
  if (result.ok) {
    confirming.value = false
    await load()
  } else action.failAction(result)
}

function onArchive() {
  if (customer.value && customer.value.active_project_count > 0) confirming.value = true
  else void archive()
}

async function restore() {
  if (!org.value || !customer.value) return
  action.busy.value = true
  action.reset()
  const result = await restoreRecord<Customer>(org.value.id, 'customers', customer.value.id, customer.value.version)
  action.busy.value = false
  if (result.ok) customer.value = result.data
  else action.failAction(result)
}

function projectSaved(project: Project) {
  addingProject.value = false
  void router.push(`/o/${org.value?.slug}/projects/${project.id}`)
}
</script>

<template>
  <section
    v-if="org && state !== 'notfound'"
    class="wide"
  >
    <BackLink
      :slug="org.slug"
      list="customers"
    />
    <p
      v-if="state === 'error'"
      class="form-alert"
      role="alert"
    >
      {{ t('catalog.loadError') }}
    </p>
    <template v-else-if="state === 'ready' && customer">
      <div class="page-head">
        <h1>
          {{ customer.name }}
          <ArchivedBadge v-if="customer.archived" />
        </h1>
        <div class="actions">
          <template v-if="!customer.archived">
            <button
              type="button"
              class="button button-secondary"
              data-testid="edit-customer"
              :disabled="org.archived"
              @click="editing = true"
            >
              {{ t('actions.edit') }}
            </button>
            <button
              type="button"
              class="button button-secondary"
              data-testid="archive-customer"
              :disabled="org.archived || action.busy.value"
              @click="onArchive"
            >
              {{ t('actions.archive') }}
            </button>
          </template>
          <button
            v-else
            type="button"
            class="button"
            data-testid="restore-customer"
            :disabled="org.archived || action.busy.value"
            @click="restore"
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
        :message="confirming ? '' : action.alertMessage.value"
        :reloadable="action.alertKind.value === 'conflict'"
        @reload="load"
      />
      <dl class="facts">
        <dt>{{ t('customers.name') }}</dt>
        <dd>{{ customer.name }}</dd>
        <dt>{{ t('customers.notes') }}</dt>
        <dd class="notes">
          {{ customer.notes || t('catalog.none') }}
        </dd>
      </dl>

      <div class="page-head sub">
        <h2>{{ t('customers.projects') }}</h2>
        <button
          v-if="!customer.archived"
          type="button"
          class="button"
          data-testid="new-project"
          :disabled="org.archived"
          @click="addingProject = true"
        >
          {{ t('projects.new') }}
        </button>
      </div>
      <p
        v-if="projects.length === 0"
        class="muted empty"
      >
        {{ t('customers.noProjects') }}
      </p>
      <table
        v-else
        class="records"
        data-testid="customer-projects"
      >
        <thead>
          <tr>
            <th scope="col">
              {{ t('catalog.name') }}
            </th>
            <th scope="col">
              {{ t('projects.timeColumn') }}
            </th>
            <th scope="col">
              {{ t('projects.mileageColumn') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="project in projects"
            :key="project.id"
          >
            <td :data-label="t('catalog.name')">
              <RouterLink :to="`/o/${org.slug}/projects/${project.id}`">
                {{ project.name }}
              </RouterLink>
              <ArchivedBadge v-if="project.archived" />
            </td>
            <td :data-label="t('projects.timeColumn')">
              {{ project.time_billable_default ? t('catalog.billable') : t('catalog.notBillable') }}
            </td>
            <td :data-label="t('projects.mileageColumn')">
              {{ project.mileage_billable_default ? t('catalog.billable') : t('catalog.notBillable') }}
            </td>
          </tr>
        </tbody>
      </table>

      <CustomerDialog
        :open="editing"
        :org="org"
        :customer="customer"
        @close="editing = false"
        @saved="saved"
        @reload="refetch"
      />
      <ProjectDialog
        :open="addingProject"
        :org="org"
        :customers="[customer]"
        :initial-customer-id="customer.id"
        @close="addingProject = false"
        @saved="projectSaved"
      />
      <RecordDialog
        :open="confirming"
        :title="t('customers.archiveConfirmTitle')"
        :submit-label="t('actions.archive')"
        :busy="action.busy.value"
        :alert="action.alertMessage.value"
        :conflict="action.alertKind.value === 'conflict'"
        @close="confirming = false"
        @submit="archive"
        @reload="confirming = false; load()"
      >
        <p data-testid="archive-confirm-text">
          {{ t('customers.archiveWithProjects', { count: customer.active_project_count }) }}
        </p>
      </RecordDialog>
    </template>
  </section>
  <NotFoundView v-else-if="!checking || state === 'notfound'">
    <BackLink
      v-if="org"
      :slug="org.slug"
      list="customers"
    />
  </NotFoundView>
</template>

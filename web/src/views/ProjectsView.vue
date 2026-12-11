<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import ArchivedBadge from '@/components/ArchivedBadge.vue'
import CatalogSearch from '@/components/CatalogSearch.vue'
import ProjectDialog from '@/components/ProjectDialog.vue'
import StatusFilter from '@/components/StatusFilter.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import { groupByCustomer, listAll, matchesSearch, type Customer, type Project } from '@/lib/catalog'
import { searchFromQuery, statusFromQuery } from '@/lib/status'
import NotFoundView from './NotFoundView.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { org, checking } = useCurrentOrg()
const status = computed(() => statusFromQuery(route.query))
const projects = ref<Project[]>([])
const search = computed(() => searchFromQuery(route.query))
// A search matches the project's name or its customer's, so typing a customer shows all its projects.
const groups = computed(() =>
  groupByCustomer(projects.value.filter((p) => matchesSearch(search.value, p.name, p.customer?.name ?? t('projects.internal')))),
)
const customers = ref<Customer[]>([])
const state = ref<'loading' | 'ready' | 'error'>('loading')
const creating = ref(false)

async function load() {
  if (!org.value) return
  state.value = 'loading'
  const [p, c] = await Promise.all([
    listAll<Project>(org.value.id, 'projects', { status: status.value }),
    listAll<Customer>(org.value.id, 'customers', { status: 'active' }),
  ])
  if (p.ok && c.ok) {
    projects.value = p.data
    customers.value = c.data
    state.value = 'ready'
  } else state.value = 'error'
}
watch([() => org.value?.id, status], load, { immediate: true })

function saved(project: Project) {
  creating.value = false
  void router.push(`/o/${org.value?.slug}/projects/${project.id}`)
}
</script>

<template>
  <section
    v-if="org"
    class="wide"
  >
    <div class="page-head">
      <h1>{{ t('projects.title') }}</h1>
      <button
        type="button"
        class="button"
        data-testid="new-project"
        :disabled="org.archived"
        @click="creating = true"
      >
        {{ t('projects.new') }}
      </button>
    </div>
    <p
      v-if="org.archived"
      class="muted"
    >
      {{ t('catalog.readOnlyArchivedOrg') }}
    </p>
    <div class="catalog-tools">
      <StatusFilter />
      <CatalogSearch :label="t('projects.search')" />
    </div>
    <p
      v-if="state === 'error'"
      class="form-alert"
      role="alert"
    >
      {{ t('catalog.loadError') }}
    </p>
    <p
      v-else-if="state === 'ready' && projects.length === 0"
      class="muted empty"
    >
      {{ status === 'active' ? t('projects.empty') : t('projects.emptyArchived') }}
    </p>
    <p
      v-else-if="state === 'ready' && groups.length === 0"
      class="muted empty"
      data-testid="catalog-no-match"
    >
      {{ t('projects.noMatch', { search: search.trim() }) }}
    </p>
    <table
      v-else-if="state === 'ready'"
      class="records grouped-records"
      data-testid="projects-table"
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
      <tbody
        v-for="group in groups"
        :key="group.key"
        data-testid="project-group"
      >
        <tr class="group-head">
          <th
            scope="colgroup"
            colspan="3"
          >
            <RouterLink
              v-if="group.name !== null"
              :to="`/o/${org.slug}/customers/${group.key}`"
              data-testid="project-group-name"
            >
              {{ group.name }}
            </RouterLink>
            <span
              v-else
              data-testid="project-group-name"
            >{{ t('projects.internal') }}</span>
            <span class="muted group-count">{{ t('projects.count', { n: group.projects.length }, group.projects.length) }}</span>
          </th>
        </tr>
        <tr
          v-for="project in group.projects"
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
    <ProjectDialog
      :open="creating"
      :org="org"
      :customers="customers"
      @close="creating = false"
      @saved="saved"
    />
  </section>
  <NotFoundView v-else-if="!checking" />
</template>

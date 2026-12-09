<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { archiveRecord, getRecord, listAll, restoreRecord, type Project, type Route } from '@/lib/catalog'
import { formatKilometers } from '@/lib/distance'
import type { Organization } from '@/lib/session'
import ArchivedBadge from './ArchivedBadge.vue'
import FormAlert from './FormAlert.vue'
import RouteDialog from './RouteDialog.vue'

const props = defineProps<{ org: Organization }>()
const { t, locale } = useI18n()
const items = ref<Route[]>([])
const projects = ref<Project[]>([])
const state = ref<'loading' | 'ready' | 'error'>('loading')
const dialog = ref<{ open: boolean; record?: Route }>({ open: false })
const action = useFormState()

async function load() {
  state.value = 'loading'
  action.reset()
  const [routes, active] = await Promise.all([
    listAll<Route>(props.org.id, 'routes', { status: 'all' }),
    listAll<Project>(props.org.id, 'projects', { status: 'active' }),
  ])
  if (routes.ok && active.ok) {
    items.value = routes.data
    projects.value = active.data
    state.value = 'ready'
  } else state.value = 'error'
}
watch(() => props.org.id, load, { immediate: true })

function saved() {
  dialog.value = { open: false }
  void load()
}

async function reloadRecord() {
  const current = dialog.value.record
  if (!current) return
  const result = await getRecord<Route>(props.org.id, 'routes', current.id)
  if (result.ok) dialog.value = { open: true, record: result.data }
}

async function toggle(route: Route) {
  action.reset()
  const run = route.archived ? restoreRecord<Route> : archiveRecord<Route>
  const result = await run(props.org.id, 'routes', route.id, route.version)
  if (result.ok) await load()
  else action.failAction(result)
}
</script>

<template>
  <section
    class="wide"
    data-testid="routes-section"
  >
    <div class="page-head sub">
      <h2>{{ t('routes.title') }}</h2>
      <button
        type="button"
        class="button"
        data-testid="new-route"
        :disabled="org.archived"
        @click="dialog = { open: true }"
      >
        {{ t('routes.new') }}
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
    >
      {{ t('routes.empty') }}
    </p>
    <table
      v-else-if="state === 'ready'"
      class="records"
      data-testid="routes-table"
    >
      <thead>
        <tr>
          <th scope="col">
            {{ t('routes.name') }}
          </th>
          <th scope="col">
            {{ t('routes.origin') }} → {{ t('routes.destination') }}
          </th>
          <th
            scope="col"
            class="num"
          >
            {{ t('routes.distance') }}
          </th>
          <th scope="col">
            {{ t('routes.defaultProject') }}
          </th>
          <th scope="col">
            <span class="sr-only">{{ t('actions.edit') }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="route in items"
          :key="route.id"
        >
          <td :data-label="t('routes.name')">
            {{ route.name }}
            <ArchivedBadge v-if="route.archived" />
          </td>
          <td :data-label="t('routes.origin') + ' → ' + t('routes.destination')">
            {{ t('routes.journey', { origin: route.origin, destination: route.destination }) }}
          </td>
          <td
            class="num"
            :data-label="t('routes.distance')"
          >
            {{ t('routes.km', { value: formatKilometers(route.distance_meters, locale) }) }}
          </td>
          <td :data-label="t('routes.defaultProject')">
            <template v-if="route.default_project">
              {{ route.default_project.name }}
              <ArchivedBadge v-if="route.default_project.archived" />
            </template>
            <template v-else>
              {{ t('catalog.none') }}
            </template>
          </td>
          <td class="row-actions">
            <button
              v-if="!route.archived"
              type="button"
              class="button button-secondary"
              :disabled="org.archived"
              @click="dialog = { open: true, record: route }"
            >
              {{ t('actions.edit') }}
            </button>
            <button
              type="button"
              class="button button-secondary"
              :disabled="org.archived"
              @click="toggle(route)"
            >
              {{ route.archived ? t('actions.restore') : t('actions.archive') }}
            </button>
          </td>
        </tr>
      </tbody>
    </table>
    <RouteDialog
      :open="dialog.open"
      :org="org"
      :projects="projects"
      :route="dialog.record"
      @close="dialog = { open: false }"
      @saved="saved"
      @reload="reloadRecord"
    />
  </section>
</template>

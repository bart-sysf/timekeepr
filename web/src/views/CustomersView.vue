<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import ArchivedBadge from '@/components/ArchivedBadge.vue'
import CatalogSearch from '@/components/CatalogSearch.vue'
import CustomerDialog from '@/components/CustomerDialog.vue'
import StatusFilter from '@/components/StatusFilter.vue'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import { listAll, matchesSearch, type Customer } from '@/lib/catalog'
import { searchFromQuery, statusFromQuery } from '@/lib/status'
import NotFoundView from './NotFoundView.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { org, checking } = useCurrentOrg()
const status = computed(() => statusFromQuery(route.query))
const customers = ref<Customer[]>([])
const search = computed(() => searchFromQuery(route.query))
const shown = computed(() => customers.value.filter((c) => matchesSearch(search.value, c.name)))
const state = ref<'loading' | 'ready' | 'error'>('loading')
const creating = ref(false)

async function load() {
  if (!org.value) return
  state.value = 'loading'
  const result = await listAll<Customer>(org.value.id, 'customers', { status: status.value })
  if (result.ok) customers.value = result.data
  state.value = result.ok ? 'ready' : 'error'
}
watch([() => org.value?.id, status], load, { immediate: true })

function saved(customer: Customer) {
  creating.value = false
  void router.push(`/o/${org.value?.slug}/customers/${customer.id}`)
}
</script>

<template>
  <section
    v-if="org"
    class="wide"
  >
    <div class="page-head">
      <h1>{{ t('customers.title') }}</h1>
      <button
        type="button"
        class="button"
        data-testid="new-customer"
        :disabled="org.archived"
        @click="creating = true"
      >
        {{ t('customers.new') }}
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
      <CatalogSearch :label="t('customers.search')" />
    </div>
    <p
      v-if="state === 'error'"
      class="form-alert"
      role="alert"
    >
      {{ t('catalog.loadError') }}
    </p>
    <p
      v-else-if="state === 'ready' && customers.length === 0"
      class="muted empty"
    >
      {{ status === 'active' ? t('customers.empty') : t('customers.emptyArchived') }}
    </p>
    <p
      v-else-if="state === 'ready' && shown.length === 0"
      class="muted empty"
      data-testid="catalog-no-match"
    >
      {{ t('customers.noMatch', { search: search.trim() }) }}
    </p>
    <table
      v-else-if="state === 'ready'"
      class="records"
      data-testid="customers-table"
    >
      <thead>
        <tr>
          <th scope="col">
            {{ t('customers.name') }}
          </th>
          <th
            scope="col"
            class="num"
          >
            {{ t('customers.activeProjects') }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="customer in shown"
          :key="customer.id"
        >
          <td :data-label="t('customers.name')">
            <RouterLink :to="`/o/${org.slug}/customers/${customer.id}`">
              {{ customer.name }}
            </RouterLink>
            <ArchivedBadge v-if="customer.archived" />
          </td>
          <td
            class="num"
            :data-label="t('customers.activeProjects')"
          >
            {{ customer.active_project_count }}
          </td>
        </tr>
      </tbody>
    </table>
    <CustomerDialog
      :open="creating"
      :org="org"
      @close="creating = false"
      @saved="saved"
    />
  </section>
  <NotFoundView v-else-if="!checking" />
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { formatTimestamp } from '@/lib/formatDate'
import type { Organization } from '@/lib/session'
import { showToast } from '@/lib/toast'
import { listTokens, revokeToken, type ApiToken, type ApiTokenCreated } from '@/lib/tokens'
import ApiTokenDialog from './ApiTokenDialog.vue'
import ApiTokenSecretDialog from './ApiTokenSecretDialog.vue'
import RecordDialog from './RecordDialog.vue'

const props = defineProps<{ org: Organization }>()
const { t, locale } = useI18n()
const items = ref<ApiToken[]>([])
const state = ref<'loading' | 'ready' | 'error'>('loading')
const creating = ref(false)
const secret = ref('')
const revoking = ref<ApiToken | null>(null)
const revocation = useFormState()
const heading = ref<HTMLElement>()
const newButton = ref<HTMLButtonElement>()

async function load() {
  const orgId = props.org.id
  const result = await listTokens(orgId)
  if (orgId !== props.org.id) return
  if (result.ok) items.value = result.data
  state.value = result.ok ? 'ready' : 'error'
}
watch(
  () => props.org.id,
  () => {
    state.value = 'loading'
    creating.value = false
    secret.value = ''
    revoking.value = null
    void load()
  },
  { immediate: true },
)

function created(result: ApiTokenCreated) {
  creating.value = false
  secret.value = result.secret
}

async function secretClosed() {
  if (!secret.value) return
  secret.value = ''
  await nextTick()
  newButton.value?.focus()
  await load()
}

function askRevoke(token: ApiToken) {
  revocation.reset()
  revoking.value = token
}

async function revoke() {
  const token = revoking.value
  if (!token) return
  revocation.busy.value = true
  revocation.reset()
  const result = await revokeToken(props.org.id, token.id)
  revocation.busy.value = false
  // Already revoked or gone is what was asked for: just show the current list.
  if (!result.ok && result.kind !== 'notfound') {
    revocation.failAction(result)
    return
  }
  revoking.value = null
  if (result.ok) showToast({ message: t('tokens.revoked') })
  await load()
  // The row that opened the dialog is gone.
  await nextTick()
  const next = newButton.value ?? heading.value
  next?.focus()
}
</script>

<template>
  <section
    class="wide"
    data-testid="api-tokens"
  >
    <div class="page-head sub">
      <h2
        ref="heading"
        tabindex="-1"
      >
        {{ t('tokens.title') }}
      </h2>
      <button
        v-if="!org.archived"
        ref="newButton"
        type="button"
        class="button"
        data-testid="token-new"
        @click="creating = true"
      >
        {{ t('tokens.new') }}
      </button>
    </div>
    <p class="muted section-intro">
      {{ t('tokens.intro') }}
    </p>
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
      data-testid="token-empty"
    >
      {{ t('tokens.empty') }}
    </p>
    <table
      v-else-if="state === 'ready'"
      class="records tokens-table"
    >
      <thead>
        <tr>
          <th scope="col">
            {{ t('tokens.label') }}
          </th>
          <th scope="col">
            {{ t('tokens.access') }}
          </th>
          <th scope="col">
            {{ t('tokens.hint') }}
          </th>
          <th scope="col">
            {{ t('tokens.created') }}
          </th>
          <th scope="col">
            {{ t('tokens.expires') }}
          </th>
          <th scope="col">
            {{ t('tokens.lastUsed') }}
          </th>
          <th scope="col">
            <span class="sr-only">{{ t('entries.actions') }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="token in items"
          :key="token.id"
          data-testid="token-row"
        >
          <td
            class="token-name"
            :data-label="t('tokens.label')"
          >
            {{ token.label }}
          </td>
          <td :data-label="t('tokens.access')">
            {{ token.preset === 'agent-reports' ? t('tokens.presetReports') : t('tokens.presetAgent') }}
          </td>
          <td :data-label="t('tokens.hint')">
            <code>{{ token.hint }}…</code>
          </td>
          <td
            class="when"
            :data-label="t('tokens.created')"
          >
            {{ formatTimestamp(token.created_at, locale) }}
          </td>
          <td
            class="when"
            :data-label="t('tokens.expires')"
          >
            <span>
              {{ formatTimestamp(token.expires_at, locale) }}
              <span
                v-if="token.expired"
                class="badge"
              >{{ t('tokens.expired') }}</span>
            </span>
          </td>
          <td
            class="when"
            :data-label="t('tokens.lastUsed')"
          >
            {{ token.last_used_at ? formatTimestamp(token.last_used_at, locale) : t('tokens.never') }}
          </td>
          <td class="row-actions">
            <button
              type="button"
              class="button button-secondary"
              :aria-label="`${t('tokens.revoke')}: ${token.label}`"
              data-testid="token-revoke"
              @click="askRevoke(token)"
            >
              {{ t('tokens.revoke') }}
            </button>
          </td>
        </tr>
      </tbody>
    </table>
    <ApiTokenDialog
      :open="creating"
      :org="org"
      @close="creating = false"
      @created="created"
    />
    <ApiTokenSecretDialog
      v-if="secret"
      :secret="secret"
      @close="secretClosed"
    />
    <RecordDialog
      class="revoke-dialog"
      :open="revoking !== null"
      :title="t('tokens.revoke')"
      :submit-label="t('tokens.revoke')"
      :busy="revocation.busy.value"
      :alert="revocation.alertMessage.value"
      @close="revoking = null"
      @submit="revoke"
    >
      <p class="token-name">
        {{ t('tokens.revokeConfirm', { label: revoking?.label ?? '' }) }}
      </p>
    </RecordDialog>
  </section>
</template>

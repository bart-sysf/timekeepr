<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormState } from '@/composables/useFormState'
import { saveTimezone } from '@/lib/catalog'
import { refreshOrganizations, type Organization } from '@/lib/session'
import FormAlert from './FormAlert.vue'
import FormField from './FormField.vue'

const props = defineProps<{ org: Organization }>()
const { t } = useI18n()
const uid = useId()
const form = useFormState()
const timezone = ref(props.org.timezone)
const saved = ref(false)

// The browser's zone list, with the organization's own zone first when the list lacks it.
const zones = computed(() => {
  const list = Intl.supportedValuesOf('timeZone')
  return list.includes(props.org.timezone) ? list : [props.org.timezone, ...list]
})

watch(() => props.org.timezone, (tz) => (timezone.value = tz))

async function save() {
  form.busy.value = true
  form.reset()
  saved.value = false
  const result = await saveTimezone(props.org, timezone.value)
  form.busy.value = false
  if (result.ok) saved.value = true
  else form.fail(result)
}

async function reload() {
  await refreshOrganizations()
  form.reset()
  timezone.value = props.org.timezone
}
</script>

<template>
  <section
    class="wide"
    data-testid="organization-section"
  >
    <h2>{{ t('settings.organization') }}</h2>
    <dl class="facts">
      <dt>{{ t('orgSettings.name') }}</dt>
      <dd>{{ org.name }}</dd>
      <dt>{{ t('orgSettings.slug') }}</dt>
      <dd>{{ org.slug }}</dd>
    </dl>
    <p class="muted">
      {{ t('orgSettings.readOnlyNote') }}
    </p>
    <form
      class="record-form inline"
      novalidate
      @submit.prevent="save"
    >
      <FormField
        :id="`${uid}-tz`"
        :label="t('orgSettings.timezone')"
        :error="form.fieldError('timezone')"
      >
        <template #default="{ describedBy }">
          <select
            :id="`${uid}-tz`"
            v-model="timezone"
            :disabled="org.archived"
            :aria-describedby="describedBy"
            data-testid="timezone"
          >
            <option
              v-for="zone in zones"
              :key="zone"
              :value="zone"
            >
              {{ zone }}
            </option>
          </select>
        </template>
      </FormField>
      <FormAlert
        :message="form.alertMessage.value"
        :reloadable="form.alertKind.value === 'conflict'"
        @reload="reload"
      />
      <div class="dialog-actions">
        <button
          type="submit"
          class="button"
          data-testid="save-timezone"
          :disabled="org.archived || form.busy.value"
        >
          {{ t('actions.save') }}
        </button>
        <p
          v-if="saved"
          class="muted"
          role="status"
          data-testid="saved"
        >
          {{ t('orgSettings.timezoneSaved') }}
        </p>
      </div>
    </form>
  </section>
</template>

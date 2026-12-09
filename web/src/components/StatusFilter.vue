<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { STATUS_CHOICES, statusFromQuery, type StatusChoice } from '@/lib/status'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const current = computed(() => statusFromQuery(route.query))

// The choice lives in ?status= so it survives a reload; "active" is the bare URL.
function choose(choice: StatusChoice) {
  const query = { ...route.query }
  if (choice === 'active') delete query.status
  else query.status = choice
  void router.replace({ query })
}
</script>

<template>
  <div
    class="segmented status-filter"
    role="radiogroup"
    :aria-label="t('status.label')"
    data-testid="status-filter"
  >
    <div class="segmented-options">
      <template
        v-for="choice in STATUS_CHOICES"
        :key="choice"
      >
        <input
          :id="`status-${choice}`"
          type="radio"
          name="status"
          :value="choice"
          :checked="current === choice"
          :data-testid="`status-${choice}`"
          @change="choose(choice)"
        >
        <label :for="`status-${choice}`">{{ t(`status.${choice}`) }}</label>
      </template>
    </div>
  </div>
</template>

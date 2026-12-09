<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useCurrentOrg } from '@/composables/useCurrentOrg'
import NotFoundView from './NotFoundView.vue'

const { t } = useI18n()
const { org, checking } = useCurrentOrg()
</script>

<template>
  <section v-if="org">
    <h1>{{ t('overview.title') }}</h1>
    <p class="muted">
      {{ t('overview.empty') }}
    </p>
  </section>
  <NotFoundView v-else-if="!checking" />
</template>

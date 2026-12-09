<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
</script>

<template>
  <section>
    <h1>{{ t('overview.title') }}</h1>
    <p class="muted">
      {{ t('overview.empty') }}
    </p>
  </section>
</template>

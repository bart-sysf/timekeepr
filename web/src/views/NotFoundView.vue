<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
</script>

<template>
  <section>
    <slot />
    <h1>{{ t('notFound.title') }}</h1>
    <p class="muted">
      {{ t('notFound.body') }}
    </p>
    <p><RouterLink to="/">{{ t('notFound.back') }}</RouterLink></p>
  </section>
</template>

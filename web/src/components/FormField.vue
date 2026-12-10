<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ id: string; label: string; error?: string; hint?: string; optional?: boolean }>()
const { t } = useI18n()
</script>

<template>
  <div class="field">
    <label :for="id">
      {{ label }}
      <span
        v-if="optional"
        class="optional"
      >{{ t('form.optional') }}</span>
    </label>
    <slot :described-by="error ? `${id}-error` : hint ? `${id}-hint` : undefined" />
    <p
      v-if="hint && !error"
      :id="`${id}-hint`"
      class="field-hint"
    >
      {{ hint }}
    </p>
    <p
      v-if="error"
      :id="`${id}-error`"
      class="field-error"
      data-testid="field-error"
    >
      {{ error }}
    </p>
  </div>
</template>

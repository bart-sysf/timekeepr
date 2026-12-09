<script setup lang="ts">
defineProps<{ id: string; label: string; error?: string; hint?: string }>()
</script>

<template>
  <div class="field">
    <label :for="id">{{ label }}</label>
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

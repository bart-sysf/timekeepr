<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ message: string; reloadable?: boolean }>()
defineEmits<{ reload: [] }>()
const { t } = useI18n()
</script>

<template>
  <div
    v-if="message"
    class="form-alert"
    role="alert"
    tabindex="-1"
    data-testid="form-alert"
  >
    <p>{{ message }}</p>
    <button
      v-if="reloadable"
      type="button"
      class="button button-secondary"
      data-testid="reload"
      @click="$emit('reload')"
    >
      {{ t('actions.reload') }}
    </button>
  </div>
</template>

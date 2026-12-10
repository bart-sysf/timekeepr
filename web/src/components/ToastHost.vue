<script setup lang="ts">
import { dismissToast, toast } from '@/lib/toast'

function act() {
  const run = toast.value?.action?.run
  dismissToast()
  run?.()
}
</script>

<template>
  <div
    class="toast-region"
    role="status"
    aria-live="polite"
  >
    <div
      v-if="toast"
      class="toast"
      data-testid="toast"
    >
      <p>{{ toast.message }}</p>
      <button
        v-if="toast.action"
        type="button"
        class="button button-secondary"
        data-testid="toast-action"
        @click="act"
      >
        {{ toast.action.label }}
      </button>
    </div>
  </div>
</template>

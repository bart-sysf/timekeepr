<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { dismissToast, holdToast, toasts, type ToastItem } from '@/lib/toast'

const { t } = useI18n()

function act(item: ToastItem) {
  dismissToast(item.id)
  item.action?.run()
}
function blurred(item: ToastItem, event: FocusEvent) {
  if (!(event.currentTarget as Element).contains(event.relatedTarget as Node | null)) holdToast(item.id, 'focus', false)
}
</script>

<template>
  <div
    class="toast-region"
    role="status"
    aria-live="polite"
  >
    <div
      v-for="item in toasts"
      :key="item.id"
      class="toast"
      data-testid="toast"
      @pointerenter="holdToast(item.id, 'pointer', true)"
      @pointerleave="holdToast(item.id, 'pointer', false)"
      @focusin="holdToast(item.id, 'focus', true)"
      @focusout="(event) => blurred(item, event)"
    >
      <p>{{ item.message }}</p>
      <button
        v-if="item.action"
        type="button"
        class="button button-secondary"
        data-testid="toast-action"
        @click="act(item)"
      >
        {{ item.action.label }}
      </button>
      <button
        type="button"
        class="toast-dismiss"
        data-testid="toast-dismiss"
        :aria-label="t('toast.dismiss')"
        @click="dismissToast(item.id)"
      >
        <svg
          viewBox="0 0 16 16"
          fill="none"
          stroke="currentColor"
          stroke-width="1.5"
          aria-hidden="true"
        >
          <path d="m4 4 8 8M12 4l-8 8" />
        </svg>
      </button>
    </div>
  </div>
</template>

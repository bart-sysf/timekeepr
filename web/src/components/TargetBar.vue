<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { formatPercent } from '@/lib/reports'

/** Progress towards an hours target; the percentage says it without the bar. */
defineProps<{ bp: number }>()
const { locale } = useI18n()
</script>

<template>
  <span class="target-progress">
    <span
      class="target-bar"
      aria-hidden="true"
    ><span :style="{ inlineSize: `${Math.min(100, bp / 100)}%` }" /></span>
    <span class="target-percent">{{ formatPercent(bp, locale) }}<slot /></span>
  </span>
</template>

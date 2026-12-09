<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useTheme } from '@/composables/useTheme'
import { savePreferences } from '@/lib/session'
import type { ThemeChoice } from '@/lib/theme'

const { t } = useI18n()
const { choice, setTheme } = useTheme()
const options: ThemeChoice[] = ['system', 'light', 'dark']

function choose(option: ThemeChoice) {
  setTheme(option)
  void savePreferences({ theme: option })
}
</script>

<template>
  <fieldset class="segmented">
    <legend>{{ t('theme.label') }}</legend>
    <div class="segmented-options">
      <template
        v-for="option in options"
        :key="option"
      >
        <input
          :id="`theme-${option}`"
          type="radio"
          name="theme"
          :value="option"
          :checked="choice === option"
          :data-testid="`theme-${option}`"
          @change="choose(option)"
        >
        <label :for="`theme-${option}`">{{ t(`theme.${option}`) }}</label>
      </template>
    </div>
  </fieldset>
</template>

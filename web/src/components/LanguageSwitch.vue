<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { setLocale } from '@/i18n'
import { LOCALES, type Locale } from '@/lib/locale'
import { savePreferences } from '@/lib/session'

const { t, locale } = useI18n()

function choose(option: Locale) {
  setLocale(option)
  void savePreferences({ language: option })
}
</script>

<template>
  <fieldset class="segmented">
    <legend>{{ t('language.label') }}</legend>
    <div class="segmented-options">
      <template
        v-for="option in LOCALES"
        :key="option"
      >
        <input
          :id="`locale-${option}`"
          type="radio"
          name="language"
          :value="option"
          :checked="locale === option"
          :lang="option"
          :data-testid="`locale-${option}`"
          @change="choose(option)"
        >
        <label
          :for="`locale-${option}`"
          :lang="option"
        >{{ t(`language.${option}`) }}</label>
      </template>
    </div>
  </fieldset>
</template>

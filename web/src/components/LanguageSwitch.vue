<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { setLocale } from '@/i18n'
import { LOCALES } from '@/lib/locale'

const { t, locale } = useI18n()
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
          @change="setLocale(option)"
        >
        <label
          :for="`locale-${option}`"
          :lang="option"
        >{{ t(`language.${option}`) }}</label>
      </template>
    </div>
  </fieldset>
</template>

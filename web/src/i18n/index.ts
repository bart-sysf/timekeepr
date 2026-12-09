import { createI18n } from 'vue-i18n'
import en from './en.json'
import nl from './nl.json'
import { detectLocale, LOCALE_KEY, type Locale } from '@/lib/locale'

const decimal = { style: 'decimal', maximumFractionDigits: 3 } as const

export function createAppI18n(locale: Locale) {
  return createI18n({
    legacy: false,
    locale,
    fallbackLocale: 'en',
    messages: { en, nl },
    numberFormats: { en: { decimal }, nl: { decimal } },
  })
}

function storedLocale(): string | null {
  try {
    return window.localStorage.getItem(LOCALE_KEY)
  } catch {
    return null
  }
}

export const i18n = createAppI18n(detectLocale(storedLocale(), navigator.languages ?? []))

/** Switches the language, remembers it and updates <html lang>. */
export function setLocale(locale: Locale): void {
  i18n.global.locale.value = locale
  document.documentElement.lang = locale
  try {
    window.localStorage.setItem(LOCALE_KEY, locale)
  } catch {
    // Storage can be blocked; the choice then lasts for this visit only.
  }
}

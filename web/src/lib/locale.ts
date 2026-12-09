export type Locale = 'en' | 'nl'

export const LOCALE_KEY = 'timekeepr.locale'
export const LOCALES: readonly Locale[] = ['en', 'nl']

function isLocale(value: string | null | undefined): value is Locale {
  return value === 'en' || value === 'nl'
}

/** A stored choice wins; otherwise the first browser language that is nl or en; otherwise English. */
export function detectLocale(stored: string | null | undefined, languages: readonly string[]): Locale {
  if (isLocale(stored)) return stored
  for (const language of languages) {
    const base = language.toLowerCase().split('-')[0]
    if (isLocale(base)) return base
  }
  return 'en'
}

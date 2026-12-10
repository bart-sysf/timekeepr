export type KilometerResult = { ok: true; meters: number } | { ok: false; reason: 'invalid' | 'precision' | 'range' }

export const MIN_METERS = 1
export const MAX_METERS = 2_000_000

const KILOMETERS = /^(\d+)(?:[.,](\d+))?$/

/**
 * Converts kilometers typed by a person into whole meters without rounding.
 * Digits with at most one decimal separator (`,` or `.`) and no thousands
 * separators; more than three decimals is refused instead of rounded.
 */
export function parseKilometers(input: string): KilometerResult {
  const match = KILOMETERS.exec(input.trim())
  if (!match) return { ok: false, reason: 'invalid' }
  const whole = match[1] ?? ''
  const fraction = match[2] ?? ''
  if (fraction.length > 3) return { ok: false, reason: 'precision' }
  // Eight or more whole digits is already past the maximum; avoid unsafe integers.
  if (whole.replace(/^0+/, '').length > 7) return { ok: false, reason: 'range' }
  const meters = Number(whole) * 1000 + Number(fraction.padEnd(3, '0'))
  if (meters < MIN_METERS || meters > MAX_METERS) return { ok: false, reason: 'range' }
  return { ok: true, meters }
}

/** Formats meters as kilometers for the locale, with at most three decimals. */
export function formatKilometers(meters: number, locale: string): string {
  return new Intl.NumberFormat(locale, { minimumFractionDigits: 0, maximumFractionDigits: 3 }).format(meters / 1000)
}

/** Meters as kilometers for an input field: no grouping, the locale's decimal mark. */
export function kilometersText(meters: number, locale: string): string {
  const text = String(meters / 1000)
  return locale === 'nl' ? text.replace('.', ',') : text
}

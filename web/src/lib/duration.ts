export type DurationResult = { ok: true; minutes: number } | { ok: false; reason: 'invalid' | 'range' }

const DECIMAL = /^(\d+)(?:[.,](\d{1,2}))?$/
const CLOCK = /^(\d+):([0-5]\d)$/
const HOURS = /^(\d+(?:[.,]\d{1,2})?)\s*h(?:\s*(\d+)\s*(?:m(?:in)?)?)?$/
const MINUTES = /^(\d+)\s*m(?:in)?$/

/** Decimal hours to whole minutes, rounded half up, in integer arithmetic. */
function decimalMinutes(text: string): number | null {
  const match = DECIMAL.exec(text)
  if (!match) return null
  const hundredths = Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'))
  return Math.round((hundredths * 60) / 100)
}

function read(text: string): number | null {
  const decimal = decimalMinutes(text)
  if (decimal !== null) return decimal
  const clock = CLOCK.exec(text)
  if (clock) return Number(clock[1]) * 60 + Number(clock[2])
  const hours = HOURS.exec(text)
  if (hours) return (decimalMinutes(hours[1] ?? '') ?? 0) + Number(hours[2] ?? 0)
  const minutes = MINUTES.exec(text)
  return minutes ? Number(minutes[1]) : null
}

/**
 * Reads a duration as a person types it: decimal hours (`2,5`), `h:mm`, or
 * hours and minutes with units (`2h 30m`, `45m`).
 */
export function parseDuration(input: string): DurationResult {
  const minutes = read(input.trim().toLowerCase())
  if (minutes === null) return { ok: false, reason: 'invalid' }
  if (minutes < 1 || minutes > 1440) return { ok: false, reason: 'range' }
  return { ok: true, minutes }
}

/** Minutes as `h:mm`, the same in every locale. */
export function formatDuration(minutes: number): string {
  return `${Math.floor(minutes / 60)}:${String(minutes % 60).padStart(2, '0')}`
}

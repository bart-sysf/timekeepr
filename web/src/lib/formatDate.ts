/** A calendar date (`YYYY-MM-DD`) for the locale, free of the browser's timezone. */
export function formatDate(date: string, locale: string): string {
  const value = new Date(`${date}T00:00:00Z`)
  if (Number.isNaN(value.getTime())) return date
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeZone: 'UTC' }).format(value)
}

/** A moment (RFC 3339) as date and time in the browser's timezone. */
export function formatTimestamp(ts: string, locale: string): string {
  const value = new Date(ts)
  if (Number.isNaN(value.getTime())) return ts
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(value)
}

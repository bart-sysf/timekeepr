// A preview of internal/timing in the browser. The server stays authoritative.

export type StartEndResult =
  | { ok: true; minutes: number }
  | { ok: false; reason: 'start_nonexistent' | 'end_nonexistent' | 'not_after_start' | 'range' }

const DAY = 86_400_000
const formats = new Map<string, Intl.DateTimeFormat>()

/** The wall clock of an instant in a zone, written as if it were UTC. */
function wallAt(ms: number, timeZone: string): number {
  let format = formats.get(timeZone)
  if (!format) {
    format = new Intl.DateTimeFormat('en-US', { timeZone, hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
    formats.set(timeZone, format)
  }
  const parts: Record<string, number> = {}
  for (const part of format.formatToParts(ms)) parts[part.type] = Number(part.value)
  return Date.UTC(parts.year ?? 0, (parts.month ?? 1) - 1, parts.day ?? 1, parts.hour ?? 0, parts.minute ?? 0)
}

const offsetAt = (ms: number, timeZone: string) => wallAt(ms, timeZone) - ms

function naiveTime(date: string, hour: number, minute: number): number {
  const [year = 0, month = 1, day = 1] = date.split('-').map(Number)
  return Date.UTC(year, month - 1, day, hour, minute)
}

/** The first instant a zone's clock shows this wall time, or null when the time is skipped. */
export function resolveWall(date: string, hour: number, minute: number, timeZone: string): number | null {
  const naive = naiveTime(date, hour, minute)
  const matches = [naive - DAY, naive, naive + DAY]
    .map((probe) => naive - offsetAt(probe, timeZone))
    .filter((candidate) => wallAt(candidate, timeZone) === naive)
  return matches.length > 0 ? Math.min(...matches) : null
}

const CLOCK = /^([01]\d|2[0-3]):([0-5]\d)$/

/** The duration of a start/end entry; `date` is `YYYY-MM-DD`, the times `HH:MM`. */
export function startEndMinutes(date: string, start: string, end: string, nextDay: boolean, timeZone: string): StartEndResult {
  const from = CLOCK.exec(start)
  if (!from) return { ok: false, reason: 'start_nonexistent' }
  const to = CLOCK.exec(end)
  if (!to) return { ok: false, reason: 'end_nonexistent' }
  const begin = resolveWall(date, Number(from[1]), Number(from[2]), timeZone)
  if (begin === null) return { ok: false, reason: 'start_nonexistent' }
  const endDate = nextDay ? new Date(naiveTime(date, 0, 0) + DAY).toISOString().slice(0, 10) : date
  const finish = resolveWall(endDate, Number(to[1]), Number(to[2]), timeZone)
  if (finish === null) return { ok: false, reason: 'end_nonexistent' }
  // HH:MM strings sort like the times they name.
  if (!nextDay && end <= start) return { ok: false, reason: 'not_after_start' }
  const minutes = Math.floor((finish - begin) / 60_000)
  if (minutes < 1 || minutes > 1440) return { ok: false, reason: 'range' }
  return { ok: true, minutes }
}

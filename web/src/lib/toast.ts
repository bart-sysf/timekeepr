import { computed, shallowRef } from 'vue'

export interface Toast {
  message: string
  action?: { label: string; run: () => void }
  timeoutMs?: number
}
export type ToastItem = Toast & { id: number }
/** What can pause a toast: the pointer or focus inside it. */
export type Hold = 'pointer' | 'focus'

const MAX_TOASTS = 3

/** The messages on screen, newest last. */
export const toasts = shallowRef<ToastItem[]>([])
/** The newest message. */
export const toast = computed(() => toasts.value.at(-1) ?? null)

interface Clock {
  timer?: ReturnType<typeof setTimeout>
  remaining: number
  started: number
  holds: Set<Hold>
}
const clocks = new Map<number, Clock>()
let lastId = 0

function start(id: number, clock: Clock): void {
  clock.started = Date.now()
  clock.timer = setTimeout(() => dismissToast(id), clock.remaining)
}

/** Dismisses one message, or all of them without an id. */
export function dismissToast(id?: number): void {
  const gone = toasts.value.filter((item) => id === undefined || item.id === id)
  for (const item of gone) {
    clearTimeout(clocks.get(item.id)?.timer)
    clocks.delete(item.id)
  }
  if (gone.length) toasts.value = toasts.value.filter((item) => !gone.includes(item))
}

export function showToast(next: Toast): number {
  // Plain messages replace each other, so only messages with an action pile up.
  const plain = next.action ? undefined : toasts.value.find((item) => !item.action)
  if (plain) dismissToast(plain.id)
  const id = ++lastId
  toasts.value = [...toasts.value, { ...next, id }]
  const clock: Clock = { remaining: next.timeoutMs ?? 6000, started: 0, holds: new Set() }
  clocks.set(id, clock)
  start(id, clock)
  if (toasts.value.length > MAX_TOASTS) {
    const older = toasts.value.slice(0, -1)
    dismissToast((older.find((item) => !item.action) ?? older[0])?.id)
  }
  return id
}

/** Stops the toast's time while something holds it; the rest runs once released. */
export function holdToast(id: number, hold: Hold, held: boolean): void {
  const clock = clocks.get(id)
  if (!clock) return
  const paused = clock.holds.size > 0
  if (held) clock.holds.add(hold)
  else clock.holds.delete(hold)
  if (!paused && clock.holds.size > 0) {
    clearTimeout(clock.timer)
    clock.remaining -= Date.now() - clock.started
  } else if (paused && clock.holds.size === 0) {
    start(id, clock)
  }
}

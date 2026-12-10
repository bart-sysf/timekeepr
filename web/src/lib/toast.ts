import { shallowRef } from 'vue'

export interface Toast {
  message: string
  action?: { label: string; run: () => void }
  timeoutMs?: number
}

/** The one message on screen; a new one replaces it. */
export const toast = shallowRef<Toast | null>(null)
let timer: ReturnType<typeof setTimeout> | undefined

export function dismissToast(): void {
  clearTimeout(timer)
  toast.value = null
}

export function showToast(next: Toast): void {
  clearTimeout(timer)
  toast.value = next
  timer = setTimeout(dismissToast, next.timeoutMs ?? 6000)
}

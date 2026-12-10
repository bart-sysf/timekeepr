import { nextTick, onMounted, ref, watch } from 'vue'

/**
 * A modal `<dialog>` that follows `open`: it focuses its first field and gives
 * focus back to whatever opened it. Escape and a backdrop click only ask the
 * owner to close.
 */
export function useModalDialog(open: () => boolean, close: () => void) {
  const dialog = ref<HTMLDialogElement>()
  let trigger: HTMLElement | null = null

  async function sync(next: boolean) {
    const el = dialog.value
    if (!el) return
    if (next && !el.open) {
      trigger = document.activeElement instanceof HTMLElement ? document.activeElement : null
      if (typeof el.showModal === 'function') el.showModal()
      else el.setAttribute('open', '')
      await nextTick()
      el.querySelector<HTMLElement>('input:not([type=hidden]), select, textarea')?.focus()
    } else if (!next && el.open) {
      if (typeof el.close === 'function') el.close()
      else el.removeAttribute('open')
      trigger?.focus()
      trigger = null
    }
  }

  watch(open, (next) => void sync(next), { flush: 'post' })
  onMounted(() => void sync(open()))

  function onClick(event: MouseEvent) {
    if (event.target === dialog.value) close()
  }

  return { dialog, onClick }
}

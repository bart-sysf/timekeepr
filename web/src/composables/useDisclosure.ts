import { onBeforeUnmount, type Ref } from 'vue'

/**
 * Closing behaviour of a `<details>` menu: Escape (with focus back on the
 * summary), a pointer outside it, and focus leaving it.
 */
export function useDisclosure(menu: Ref<HTMLDetailsElement | undefined>) {
  function close(restoreFocus = false) {
    if (!menu.value?.open) return
    menu.value.open = false
    if (restoreFocus) menu.value.querySelector('summary')?.focus()
  }
  function onOutside(event: Event) {
    if (!menu.value?.contains(event.target as Node)) close()
  }
  function onToggle() {
    if (menu.value?.open) document.addEventListener('pointerdown', onOutside)
    else document.removeEventListener('pointerdown', onOutside)
  }
  function onFocusOut(event: FocusEvent) {
    const next = event.relatedTarget as Node | null
    if (next && !menu.value?.contains(next)) close()
  }
  onBeforeUnmount(() => document.removeEventListener('pointerdown', onOutside))
  return { close, onToggle, onFocusOut }
}

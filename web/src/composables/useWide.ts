import { onBeforeUnmount, ref, type Ref } from 'vue'

/** True from 640px up, where the entry panel and filters are always open. */
export function useWide(): Ref<boolean> {
  const query = typeof window.matchMedia === 'function' ? window.matchMedia('(min-width: 40rem)') : null
  const wide = ref(query?.matches ?? true)
  const update = (event: MediaQueryListEvent) => (wide.value = event.matches)
  query?.addEventListener('change', update)
  onBeforeUnmount(() => query?.removeEventListener('change', update))
  return wide
}

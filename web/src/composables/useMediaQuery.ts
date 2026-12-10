import { onBeforeUnmount, ref, type Ref } from 'vue'

/** Follows a media query; true where `matchMedia` is missing. */
export function useMediaQuery(media: string): Ref<boolean> {
  const query = typeof window.matchMedia === 'function' ? window.matchMedia(media) : null
  const matches = ref(query?.matches ?? true)
  const update = (event: MediaQueryListEvent) => (matches.value = event.matches)
  query?.addEventListener('change', update)
  onBeforeUnmount(() => query?.removeEventListener('change', update))
  return matches
}

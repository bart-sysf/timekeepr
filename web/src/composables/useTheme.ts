import { onScopeDispose, readonly, ref } from 'vue'
import { applyTheme, parseTheme, resolveTheme, THEME_KEY, type ThemeChoice } from '@/lib/theme'

const query = '(prefers-color-scheme: dark)'

function read(): ThemeChoice {
  try {
    return parseTheme(window.localStorage.getItem(THEME_KEY))
  } catch {
    return 'system'
  }
}

const choice = ref<ThemeChoice>(read())

function prefersDark(): boolean {
  return window.matchMedia?.(query).matches ?? false
}

function apply(): void {
  applyTheme(resolveTheme(choice.value, prefersDark()))
}

export function setTheme(next: ThemeChoice): void {
  choice.value = next
  try {
    window.localStorage.setItem(THEME_KEY, next)
  } catch {
    // Storage can be blocked; the choice then lasts for this visit only.
  }
  apply()
}

/** The theme choice. In system mode it follows prefers-color-scheme live. */
export function useTheme() {
  choice.value = read()
  apply()
  const media = window.matchMedia?.(query)
  const onChange = () => {
    if (choice.value === 'system') apply()
  }
  media?.addEventListener('change', onChange)
  onScopeDispose(() => media?.removeEventListener('change', onChange))
  return { choice: readonly(choice), setTheme }
}

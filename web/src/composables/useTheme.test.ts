import { mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTheme, useTheme } from './useTheme'

type Listener = () => void

function stubMatchMedia(initialDark: boolean) {
  let dark = initialDark
  const listeners = new Set<Listener>()
  vi.stubGlobal('matchMedia', () => ({
    get matches() {
      return dark
    },
    addEventListener: (_: string, fn: Listener) => listeners.add(fn),
    removeEventListener: (_: string, fn: Listener) => listeners.delete(fn),
  }))
  return {
    change(next: boolean) {
      dark = next
      listeners.forEach((fn) => fn())
    },
    listeners,
  }
}

const Probe = defineComponent({
  setup() {
    useTheme()
    return () => null
  },
})

beforeEach(() => localStorage.clear())
afterEach(() => vi.unstubAllGlobals())

describe('useTheme', () => {
  it('follows prefers-color-scheme live in system mode', () => {
    const media = stubMatchMedia(false)
    const wrapper = mount(Probe)
    setTheme('system')
    expect(document.documentElement.dataset.theme).toBe('light')
    media.change(true)
    expect(document.documentElement.dataset.theme).toBe('dark')
    media.change(false)
    expect(document.documentElement.dataset.theme).toBe('light')
    wrapper.unmount()
    expect(media.listeners.size).toBe(0)
  })

  it('ignores system changes once light or dark is chosen', () => {
    const media = stubMatchMedia(false)
    const wrapper = mount(Probe)
    setTheme('light')
    media.change(true)
    expect(document.documentElement.dataset.theme).toBe('light')
    wrapper.unmount()
  })
})

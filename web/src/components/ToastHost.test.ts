import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n, setLocale } from '@/i18n'
import { dismissToast, showToast, toast } from '@/lib/toast'
import ToastHost from './ToastHost.vue'

beforeEach(() => {
  setLocale('en')
  vi.useFakeTimers()
})
const host = () => mount(ToastHost, { global: { plugins: [i18n] } })
type Host = ReturnType<typeof host>
const shown = (wrapper: Host) => wrapper.findAll('[data-testid="toast"]').map((t) => t.text())
const undo = { label: 'Undo', run: () => {} }
const pass = async (wrapper: Host, ms: number) => {
  vi.advanceTimersByTime(ms)
  await wrapper.vm.$nextTick()
}
afterEach(() => {
  dismissToast()
  vi.useRealTimers()
})

describe('toast host', () => {
  it('is one polite status region that exists before any message', () => {
    const wrapper = host()
    const region = wrapper.get('[role="status"]')
    expect(region.attributes('aria-live')).toBe('polite')
    expect(region.text()).toBe('')
  })

  it('shows one message at a time and removes it after its time', async () => {
    const wrapper = host()
    showToast({ message: 'First' })
    showToast({ message: 'Second' })
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toBe('Second')
    vi.advanceTimersByTime(5999)
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toBe('Second')
    vi.advanceTimersByTime(1)
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toBe('')
  })

  it('runs the action once and closes', async () => {
    const run = vi.fn()
    const wrapper = host()
    showToast({ message: 'Entry deleted', action: { label: 'Undo', run }, timeoutMs: 10_000 })
    await wrapper.vm.$nextTick()
    await wrapper.get('button').trigger('click')
    expect(run).toHaveBeenCalledTimes(1)
    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('stacks up to three toasts', async () => {
    const wrapper = host()
    showToast({ message: 'Plain' })
    showToast({ message: 'One', action: undo })
    showToast({ message: 'Two', action: undo })
    await pass(wrapper, 0)
    expect(shown(wrapper)).toEqual(['Plain', 'OneUndo', 'TwoUndo'])
    showToast({ message: 'Three', action: undo })
    await pass(wrapper, 0)
    expect(shown(wrapper)).toEqual(['OneUndo', 'TwoUndo', 'ThreeUndo'])
  })

  it('evicts the oldest action toast when three are shown', async () => {
    const wrapper = host()
    for (const message of ['One', 'Two', 'Three', 'Four']) showToast({ message, action: undo })
    await pass(wrapper, 0)
    expect(shown(wrapper)).toEqual(['TwoUndo', 'ThreeUndo', 'FourUndo'])
    // A new message is never the one dropped.
    showToast({ message: 'Failed' })
    await pass(wrapper, 0)
    expect(shown(wrapper)).toEqual(['ThreeUndo', 'FourUndo', 'Failed'])
  })

  it('pauses while hovered or focused', async () => {
    const wrapper = host()
    for (const [enter, leave] of [
      ['pointerenter', 'pointerleave'],
      ['focusin', 'focusout'],
    ] as const) {
      showToast({ message: 'Entry deleted', timeoutMs: 10_000 })
      await pass(wrapper, 4000)
      await wrapper.get('[data-testid="toast"]').trigger(enter)
      await pass(wrapper, 20_000)
      expect(shown(wrapper)).toEqual(['Entry deleted'])
      await wrapper.get('[data-testid="toast"]').trigger(leave)
      await pass(wrapper, 5999)
      expect(shown(wrapper)).toEqual(['Entry deleted'])
      await pass(wrapper, 1)
      expect(shown(wrapper)).toEqual([])
    }
  })

  it('stays paused until both the pointer and focus have left', async () => {
    const wrapper = host()
    showToast({ message: 'Entry deleted', action: undo })
    await pass(wrapper, 0)
    const item = wrapper.get('[data-testid="toast"]')
    await item.trigger('pointerenter')
    await item.trigger('focusin')
    await item.trigger('pointerleave')
    await pass(wrapper, 60_000)
    expect(shown(wrapper)).toHaveLength(1)
    // Focus moving between the toast's own buttons is not leaving it.
    await item.trigger('focusout', { relatedTarget: wrapper.get('[data-testid="toast-dismiss"]').element })
    await pass(wrapper, 60_000)
    expect(shown(wrapper)).toHaveLength(1)
  })

  it('dismisses one toast', async () => {
    const wrapper = host()
    showToast({ message: 'One', action: undo })
    showToast({ message: 'Two', action: undo })
    await pass(wrapper, 0)
    const dismiss = wrapper.get('[data-testid="toast-dismiss"]')
    expect(dismiss.attributes('aria-label')).toBe('Dismiss')
    expect(dismiss.text()).toBe('')
    await dismiss.trigger('click')
    expect(shown(wrapper)).toEqual(['TwoUndo'])
  })

  it('dismisses all without an id', async () => {
    const wrapper = host()
    showToast({ message: 'One', action: undo })
    showToast({ message: 'Two', action: undo })
    dismissToast()
    await pass(wrapper, 0)
    expect(shown(wrapper)).toEqual([])
  })

  it('keeps toast readable for existing callers', () => {
    expect(toast.value).toBeNull()
    const first = showToast({ message: 'One', action: undo })
    const second = showToast({ message: 'Two' })
    expect(second).toBeGreaterThan(first)
    expect(toast.value?.message).toBe('Two')
    dismissToast(second)
    expect(toast.value?.message).toBe('One')
  })
})

import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { dismissToast, showToast } from '@/lib/toast'
import ToastHost from './ToastHost.vue'

beforeEach(() => vi.useFakeTimers())
afterEach(() => {
  dismissToast()
  vi.useRealTimers()
})

describe('toast host', () => {
  it('is one polite status region that exists before any message', () => {
    const wrapper = mount(ToastHost)
    const region = wrapper.get('[role="status"]')
    expect(region.attributes('aria-live')).toBe('polite')
    expect(region.text()).toBe('')
  })

  it('shows one message at a time and removes it after its time', async () => {
    const wrapper = mount(ToastHost)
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
    const wrapper = mount(ToastHost)
    showToast({ message: 'Entry deleted', action: { label: 'Undo', run }, timeoutMs: 10_000 })
    await wrapper.vm.$nextTick()
    await wrapper.get('button').trigger('click')
    expect(run).toHaveBeenCalledTimes(1)
    expect(wrapper.find('button').exists()).toBe(false)
  })
})

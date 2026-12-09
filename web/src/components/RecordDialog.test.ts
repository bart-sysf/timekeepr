/* eslint-disable vue/one-component-per-file -- small inline harness components */
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { i18n } from '@/i18n'
import { useFormState } from '@/composables/useFormState'
import type { Failure } from '@/lib/catalog'
import FormField from './FormField.vue'
import RecordDialog from './RecordDialog.vue'

const failure = (kind: Failure['kind'], fields: Record<string, string> = {}, code = ''): Failure => ({ ok: false, kind, status: 409, code, fields })

// A small form built like the real dialogs: useFormState feeds the field errors and the alert.
function harness() {
  const reloaded = ref(0)
  const Wrapper = defineComponent({
    setup() {
      const form = useFormState()
      return { form, reloaded }
    },
    render() {
      const form = this.form
      return h(
        RecordDialog,
        {
          open: true,
          title: 'New customer',
          alert: form.alertMessage.value,
          conflict: form.alertKind.value === 'conflict',
          onReload: () => reloaded.value++,
        },
        () => h(FormField, { id: 'f-name', label: 'Name', error: form.fieldError('name') }, () => h('input', { id: 'f-name' })),
      )
    },
  })
  const wrapper = mount(Wrapper, { global: { plugins: [i18n] }, attachTo: document.body })
  return { form: wrapper.vm.form, reloaded, wrapper }
}

describe('RecordDialog', () => {
  it('shows server field errors next to the field', async () => {
    const { form, wrapper } = harness()
    for (const [code, text] of [
      ['taken', 'Another active item already uses this name.'],
      ['unavailable', "This choice isn't available."],
      ['invalid', "This value isn't valid."],
      ['required', 'This field is required.'],
    ] as const) {
      form.fail(failure('fields', { name: code }))
      await flushPromises()
      expect(wrapper.find('[data-testid="field-error"]').text()).toBe(text)
      expect(wrapper.find('[data-testid="form-alert"]').exists()).toBe(false)
    }
    wrapper.unmount()
  })

  it('shows the conflict alert with a Reload button that asks the owner to refetch', async () => {
    const { form, reloaded, wrapper } = harness()
    form.fail(failure('conflict', {}, 'version_conflict'))
    await flushPromises()
    expect(wrapper.find('[data-testid="form-alert"]').text()).toContain('This item was changed elsewhere. Reload to see the latest version.')
    await wrapper.find('[data-testid="reload"]').trigger('click')
    expect(reloaded.value).toBe(1)
    wrapper.unmount()
  })

  it('shows the archived-organization alert without a Reload button', async () => {
    const { form, wrapper } = harness()
    form.fail(failure('archived', {}, 'organization_archived'))
    await flushPromises()
    expect(wrapper.find('[data-testid="form-alert"]').text()).toBe('This organization is archived.')
    expect(wrapper.find('[data-testid="reload"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('asks the owner to close on Cancel and Escape, and returns focus to the trigger', async () => {
    const trigger = document.createElement('button')
    document.body.append(trigger)
    trigger.focus()
    const open = ref(false)
    const closed = ref(0)
    const Wrapper = defineComponent({
      render: () => h(RecordDialog, { open: open.value, title: 'T', onClose: () => closed.value++ }, () => h('input')),
    })
    const wrapper = mount(Wrapper, { global: { plugins: [i18n] }, attachTo: document.body })
    open.value = true
    await flushPromises()
    expect(wrapper.find('dialog').attributes('open')).toBeDefined()
    expect(document.activeElement?.tagName).toBe('INPUT')
    await wrapper.find('[data-testid="dialog-cancel"]').trigger('click')
    await wrapper.find('dialog').trigger('cancel')
    expect(closed.value).toBe(2)
    open.value = false
    await flushPromises()
    expect(wrapper.find('dialog').attributes('open')).toBeUndefined()
    expect(document.activeElement).toBe(trigger)
    wrapper.unmount()
    trigger.remove()
  })
})

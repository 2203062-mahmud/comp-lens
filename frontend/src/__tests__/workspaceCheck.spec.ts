import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { api } from '@/api/client'
import WorkspaceView from '@/views/WorkspaceView.vue'

const CodeEditorStub = {
  props: ['modelValue'],
  emits: ['update:modelValue', 'paste'],
  template:
    '<textarea :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
}

async function mountWorkspace() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: WorkspaceView }],
  })
  const wrapper = mount(WorkspaceView, {
    global: {
      plugins: [router],
      stubs: { CodeEditor: CodeEditorStub, EngineSelector: true, RouterLink: RouterLinkStub },
    },
  })
  await flushPromises()
  return wrapper
}

describe('audit form code check', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    setActivePinia(createPinia())
    vi.spyOn(api, 'listLLMConfigs').mockResolvedValue({ items: [] })
    vi.spyOn(api, 'checkAllLLMStatuses').mockResolvedValue({ items: [] })
    vi.spyOn(api, 'listRules').mockResolvedValue({ items: [] })
  })

  it('starts empty and enables the audit only after the code passes', async () => {
    const check = vi.spyOn(api, 'checkSource').mockResolvedValue({
      valid: false,
      file_type: 'vue_sfc',
      line_count: 2,
      issues: [
        {
          rule_code: 'SYNTAX-ERROR',
          title: 'Unclosed <div> tag',
          line_start: 2,
          rationale: '',
          suggested_fix: null,
        },
      ],
    })
    const wrapper = await mountWorkspace()
    const run = () => wrapper.find('.run-audit-btn').element as HTMLButtonElement

    expect(wrapper.find<HTMLInputElement>('#ws-filename').element.value).toBe('')
    expect(wrapper.find('textarea').element.value).toBe('')
    expect(wrapper.find('select#ws-filetype').exists()).toBe(false)
    expect(run().disabled).toBe(true)

    await wrapper.find('textarea').setValue('<template>\n<div>')
    await vi.advanceTimersByTimeAsync(600)
    expect(wrapper.text()).toContain('Unclosed <div> tag')
    expect(wrapper.text()).toContain('Line 2')
    expect(run().disabled).toBe(true)

    check.mockResolvedValue({ valid: true, file_type: 'vue_sfc', line_count: 3, issues: [] })
    await wrapper.find('textarea').setValue('<template>\n<div></div>\n</template>')
    expect(run().disabled).toBe(true)
    await vi.advanceTimersByTimeAsync(600)
    expect(wrapper.text()).toContain('Detected: Vue component')
    expect(run().disabled).toBe(false)
  })
})

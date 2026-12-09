import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import router from '@/router'
import App from '@/App.vue'
import ScoreGauge from '@/components/ScoreGauge.vue'
import IssueCard from '@/components/IssueCard.vue'
import EngineSelector from '@/components/EngineSelector.vue'
import type { AuditIssue, ProviderStatusItem } from '@/api/types'

describe('CompLens Frontend Suite', () => {
  it('renders navigation links and auth shell', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)

    await router.push('/login')
    await router.isReady()

    const wrapper = mount(App, {
      global: {
        plugins: [pinia, router],
      },
    })

    expect(wrapper.text()).toContain('CompLens')
    expect(wrapper.text()).toContain('Workspace')
    expect(wrapper.text()).toContain('Dashboard')
    expect(wrapper.text()).toContain('Settings')
    expect(wrapper.text()).toContain('Sign in to CompLens')
  })

  it('renders ScoreGauge with accessible meter attributes', () => {
    const wrapper = mount(ScoreGauge, {
      props: {
        label: 'WCAG 2.1 Accessibility',
        score: 91,
        subtitle: 'Pass threshold >= 85',
      },
    })
    expect(wrapper.attributes('role')).toBe('meter')
    expect(wrapper.attributes('aria-valuenow')).toBe('91')
    expect(wrapper.text()).toContain('Pass')
  })

  it('renders IssueCard with WCAG criterion, rationale, and line jump event', async () => {
    const sampleIssue: AuditIssue = {
      id: 'iss-1',
      report_id: 'rep-1',
      category: 'accessibility',
      severity: 'critical',
      rule_code: 'WCAG-2.1.1',
      title: 'Non-interactive div has click handler',
      line_start: 12,
      line_end: 12,
      code_snippet: '<div @click="submit">Go</div>',
      suggested_fix: '<button type="button" @click="submit">Go</button>',
      rationale: 'Keyboard-only users cannot Tab to a plain div.',
      wcag_criterion: 'WCAG 2.1.1 Keyboard (Level A)',
    }

    const wrapper = mount(IssueCard, {
      props: { issue: sampleIssue },
    })

    expect(wrapper.text()).toContain('WCAG-2.1.1')
    expect(wrapper.text()).toContain('Keyboard-only users cannot Tab to a plain div.')
    await wrapper.find('.line-btn').trigger('click')
    expect(wrapper.emitted('jumpToLine')?.[0]).toEqual([12])
  })

  it('marks inactive and unconfigured providers as faded in EngineSelector', async () => {
    const sampleItems: ProviderStatusItem[] = [
      {
        id: 'offline_ast',
        config_id: null,
        label: 'Deterministic AST Engine',
        provider_type: 'offline_ast',
        provider_name: 'complens-ast',
        model_name: 'complens-ast-engine',
        is_default: false,
        configured: true,
        status: 'active',
        reason: 'Ready',
        latency_ms: 1,
      },
      {
        id: 'unconfigured:gemini',
        config_id: null,
        label: 'Google Gemini (Cloud API)',
        provider_type: 'remote_api',
        provider_name: 'gemini',
        model_name: 'gemini-2.5-flash',
        is_default: false,
        configured: false,
        status: 'unconfigured',
        reason: 'No API key saved',
        latency_ms: 0,
      },
    ]

    const wrapper = mount(EngineSelector, {
      props: {
        modelValue: 'offline_ast',
        items: sampleItems,
      },
    })

    await wrapper.find('.selector-trigger').trigger('click')
    const options = wrapper.findAll('.menu-option')
    expect(options[0]?.classes()).not.toContain('faded')
    expect(options[1]?.classes()).toContain('faded')
    expect(options[1]?.text()).toContain('Unconfigured')

    await options[1]!.trigger('click')
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual(['unconfigured:gemini'])
  })
})

import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { ApiError, api } from '@/api/client'
import type { LLMConfig, LLMTestResult, ProviderStatusItem, ProviderType } from '@/api/types'

const UNCONFIGURED_CLOUD_CATALOG: Array<{ key: string; label: string; model: string }> = [
  { key: 'gemini', label: 'Google Gemini (Cloud API)', model: 'gemini-2.5-flash' },
  { key: 'openai', label: 'OpenAI (Cloud API)', model: 'gpt-4o-mini' },
  { key: 'deepseek', label: 'DeepSeek (Cloud API)', model: 'deepseek-chat' },
  { key: 'groq', label: 'Groq Cloud (LPU API)', model: 'llama-3.3-70b-versatile' },
]

export const useLLMSettingsStore = defineStore('llmSettings', () => {
  const configs = ref<LLMConfig[]>([])
  const providerStatuses = ref<ProviderStatusItem[]>([])
  const loading = ref(false)
  const testing = ref(false)
  const checkingStatuses = ref(false)
  const lastTestResult = ref<LLMTestResult | null>(null)
  const error = ref<string | null>(null)

  const defaultConfig = computed(
    () => configs.value.find((c) => c.is_default) ?? configs.value[0] ?? null,
  )

  const statusByConfigId = computed<Record<string, ProviderStatusItem>>(() => {
    const map: Record<string, ProviderStatusItem> = {}
    for (const item of providerStatuses.value) {
      if (item.config_id) {
        map[item.config_id] = item
      }
      map[item.id] = item
    }
    return map
  })

  async function fetchConfigs(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      const res = await api.listLLMConfigs()
      configs.value = res.items
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to load LLM configs'
    } finally {
      loading.value = false
    }
  }

  async function buildFallbackClientStatuses(): Promise<ProviderStatusItem[]> {
    const items: ProviderStatusItem[] = [
      {
        id: 'offline_ast',
        config_id: null,
        label: 'Deterministic Tree-sitter AST Engine',
        provider_type: 'offline_ast',
        provider_name: 'complens-ast',
        model_name: 'complens-ast-engine',
        is_default: false,
        configured: true,
        status: 'active',
        reason: 'Built-in static AST & WCAG luminance engine — always active (0 credits).',
        latency_ms: 1,
      },
    ]

    const configuredNames = new Set<string>()
    let hasSavedOllama = false

    const savedChecks = await Promise.all(
      configs.value.map(async (cfg): Promise<ProviderStatusItem> => {
        configuredNames.add(cfg.provider_name.toLowerCase().trim())
        if (cfg.provider_type === 'local_ollama') hasSavedOllama = true
        try {
          const res = await api.testLLMConnection({ config_id: cfg.id })
          const modelOk = res.model_available ?? true
          const active = res.ok && modelOk
          return {
            id: cfg.id,
            config_id: cfg.id,
            label: cfg.label,
            provider_type: cfg.provider_type,
            provider_name: cfg.provider_name,
            model_name: cfg.model_name,
            key_hint: cfg.key_hint,
            is_default: cfg.is_default,
            configured: true,
            status: active ? 'active' : 'inactive',
            reason: res.message,
            latency_ms: res.latency_ms,
            available_models: res.models,
          }
        } catch (err) {
          return {
            id: cfg.id,
            config_id: cfg.id,
            label: cfg.label,
            provider_type: cfg.provider_type,
            provider_name: cfg.provider_name,
            model_name: cfg.model_name,
            key_hint: cfg.key_hint,
            is_default: cfg.is_default,
            configured: true,
            status: 'inactive',
            reason: err instanceof Error ? err.message : 'Zero-credit verification failed.',
            latency_ms: 0,
          }
        }
      }),
    )
    items.push(...savedChecks)

    if (!hasSavedOllama) {
      try {
        const res = await api.testLLMConnection({
          provider_type: 'local_ollama',
          provider_name: 'ollama',
          base_url: 'http://127.0.0.1:11434/v1',
          model_name: 'qwen2.5-coder:7b',
        })
        const active = res.ok && (res.models?.length ?? 0) > 0
        const resolvedModel =
          active && !(res.model_available ?? true) && res.models[0]
            ? res.models[0]
            : 'qwen2.5-coder:7b'
        items.push({
          id: 'local_ollama_quick',
          config_id: null,
          label: 'Local Ollama (Private / Offline AI)',
          provider_type: 'local_ollama',
          provider_name: 'ollama',
          model_name: resolvedModel,
          is_default: false,
          configured: true,
          status: active ? 'active' : 'inactive',
          reason: res.message,
          latency_ms: res.latency_ms,
          available_models: res.models,
        })
      } catch {
        items.push({
          id: 'local_ollama_quick',
          config_id: null,
          label: 'Local Ollama (Private / Offline AI)',
          provider_type: 'local_ollama',
          provider_name: 'ollama',
          model_name: 'qwen2.5-coder:7b',
          is_default: false,
          configured: true,
          status: 'inactive',
          reason: 'Local Ollama daemon is offline (run `ollama serve`).',
          latency_ms: 0,
        })
      }
    }

    for (const c of UNCONFIGURED_CLOUD_CATALOG) {
      if (!configuredNames.has(c.key)) {
        items.push({
          id: `unconfigured:${c.key}`,
          config_id: null,
          label: c.label,
          provider_type: 'remote_api',
          provider_name: c.key,
          model_name: c.model,
          is_default: false,
          configured: false,
          status: 'unconfigured',
          reason: `${c.label} has no API key saved yet. Add an API key in Settings to activate this model.`,
          latency_ms: 0,
        })
      }
    }

    return items
  }

  async function refreshAllStatuses(): Promise<void> {
    checkingStatuses.value = true
    try {
      const res = await api.checkAllLLMStatuses()
      providerStatuses.value = res.items
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        await fetchConfigs()
        providerStatuses.value = await buildFallbackClientStatuses()
      } else {
        await fetchConfigs()
        providerStatuses.value = await buildFallbackClientStatuses()
      }
    } finally {
      checkingStatuses.value = false
    }
  }

  async function createConfig(payload: {
    label: string
    provider_type: ProviderType
    provider_name: string
    base_url: string
    model_name: string
    api_key?: string
    is_default?: boolean
  }): Promise<LLMConfig> {
    loading.value = true
    error.value = null
    try {
      const res = await api.createLLMConfig(payload)
      await fetchConfigs()
      await refreshAllStatuses()
      return res.config
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to save LLM config'
      throw err
    } finally {
      loading.value = false
    }
  }

  async function setDefault(id: string): Promise<void> {
    await api.setDefaultLLMConfig(id)
    await fetchConfigs()
    await refreshAllStatuses()
  }

  async function removeConfig(id: string): Promise<void> {
    await api.deleteLLMConfig(id)
    configs.value = configs.value.filter((c) => c.id !== id)
    await refreshAllStatuses()
  }

  async function testConnection(payload: {
    config_id?: string
    provider_type?: ProviderType
    provider_name?: string
    base_url?: string
    model_name?: string
    api_key?: string
  }): Promise<LLMTestResult> {
    testing.value = true
    lastTestResult.value = null
    try {
      const res = await api.testLLMConnection(payload)
      lastTestResult.value = res
      // Update cached row status immediately if testing a saved config
      if (payload.config_id) {
        const idx = providerStatuses.value.findIndex((p) => p.config_id === payload.config_id)
        if (idx !== -1) {
          const existing = providerStatuses.value[idx]!
          const isAct = res.ok && (res.model_available ?? true)
          providerStatuses.value[idx] = {
            ...existing,
            status: isAct ? 'active' : 'inactive',
            reason: res.message,
            latency_ms: res.latency_ms,
            available_models: res.models,
          }
        }
      }
      return res
    } catch (err) {
      const fallback: LLMTestResult = {
        ok: false,
        model_available: false,
        status: 'inactive',
        provider_type: payload.provider_type ?? 'local_ollama',
        message: err instanceof Error ? err.message : 'Connection check failed',
        latency_ms: 0,
        models: [],
      }
      lastTestResult.value = fallback
      return fallback
    } finally {
      testing.value = false
    }
  }

  return {
    configs,
    providerStatuses,
    statusByConfigId,
    defaultConfig,
    loading,
    testing,
    checkingStatuses,
    lastTestResult,
    error,
    fetchConfigs,
    refreshAllStatuses,
    createConfig,
    setDefault,
    removeConfig,
    testConnection,
  }
})

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useLLMSettingsStore } from '@/stores/llmSettingsStore'
import { useRuleStore } from '@/stores/ruleStore'
import type { ProviderType, TestFramework, WCAGLevel } from '@/api/types'

const llmStore = useLLMSettingsStore()
const ruleStore = useRuleStore()

const PROVIDER_PRESETS: Record<string, { url: string; model: string; type: ProviderType }> = {
  gemini: {
    type: 'remote_api',
    url: 'https://generativelanguage.googleapis.com/v1beta/openai',
    model: 'gemini-2.5-flash',
  },
  openai: {
    type: 'remote_api',
    url: 'https://api.openai.com/v1',
    model: 'gpt-4o-mini',
  },
  deepseek: {
    type: 'remote_api',
    url: 'https://api.deepseek.com/v1',
    model: 'deepseek-chat',
  },
  groq: {
    type: 'remote_api',
    url: 'https://api.groq.com/openai/v1',
    model: 'llama-3.3-70b-versatile',
  },
  ollama: {
    type: 'local_ollama',
    url: 'http://127.0.0.1:11434/v1',
    model: 'qwen2.5-coder:7b',
  },
}

const llmForm = reactive({
  label: 'Local Ollama (Qwen Coder)',
  provider_type: 'local_ollama' as ProviderType,
  provider_name: 'ollama',
  base_url: 'http://127.0.0.1:11434/v1',
  model_name: 'qwen2.5-coder:7b',
  api_key: '',
  is_default: true,
})

const discoveredModels = ref<string[]>([])
const llmNotice = ref<string | null>(null)

const AVAILABLE_RULES = [
  { code: 'WCAG-2.1.1', label: 'Keyboard Accessible Interactive Elements (WCAG 2.1.1)' },
  { code: 'WCAG-1.1.1', label: 'Image Alt Text Enforcement (WCAG 1.1.1)' },
  { code: 'WCAG-1.3.1', label: 'Form Input Label Association (WCAG 1.3.1)' },
  { code: 'WCAG-1.4.3', label: 'Minimum 4.5:1 Color Contrast Math (WCAG 1.4.3)' },
  { code: 'WCAG-2.4.7', label: 'Preserve Visible Keyboard Focus Ring (WCAG 2.4.7)' },
  { code: 'vue-require-v-for-key', label: 'Require Unique :key on v-for Loops' },
  { code: 'vue-no-untyped-props', label: 'Disallow Untyped / any Props in defineProps' },
  { code: 'ts-no-explicit-any', label: 'Disallow Explicit TypeScript any' },
  { code: 'vue-no-reactive-destructure', label: 'Prevent Reactivity Loss on Destructuring' },
  { code: 'vue-require-scoped-style', label: 'Require Scoped Component Stylesheets' },
]

const ruleForm = reactive({
  name: '',
  description: '',
  wcag_level: 'AA' as WCAGLevel,
  test_runner: 'vitest' as TestFramework,
  toggles: Object.fromEntries(AVAILABLE_RULES.map((r) => [r.code, true])) as Record<
    string,
    boolean
  >,
})

onMounted(async () => {
  await Promise.all([
    llmStore.fetchConfigs(),
    ruleStore.fetchProfiles(),
    llmStore.refreshAllStatuses(),
  ])
})

function applyPreset(presetKey: string): void {
  const p = PROVIDER_PRESETS[presetKey]
  if (!p) return
  llmForm.provider_name = presetKey
  llmForm.provider_type = p.type
  llmForm.base_url = p.url
  llmForm.model_name = p.model
  llmForm.label =
    presetKey === 'ollama' ? 'Local Ollama' : `Remote ${presetKey.toUpperCase()} Key`
  discoveredModels.value = []
}

async function handleTestFormConnection(): Promise<void> {
  llmNotice.value = null
  const res = await llmStore.testConnection({
    provider_type: llmForm.provider_type,
    provider_name: llmForm.provider_name,
    base_url: llmForm.base_url,
    model_name: llmForm.model_name,
    api_key: llmForm.api_key,
  })
  discoveredModels.value = res.models
  const firstModel = res.models[0]
  if (firstModel && !res.models.includes(llmForm.model_name)) {
    llmForm.model_name = firstModel
  }
}

async function handleSaveLLM(): Promise<void> {
  llmNotice.value = null
  await llmStore.createConfig({
    label: llmForm.label,
    provider_type: llmForm.provider_type,
    provider_name: llmForm.provider_name,
    base_url: llmForm.base_url,
    model_name: llmForm.model_name,
    api_key: llmForm.api_key || undefined,
    is_default: llmForm.is_default,
  })
  llmForm.api_key = ''
  llmNotice.value = 'LLM configuration encrypted with AES-256-GCM and verified (0 credits).'
}

async function handleTestSavedConfig(id: string): Promise<void> {
  await llmStore.testConnection({ config_id: id })
}

async function handleCreateRuleProfile(): Promise<void> {
  if (!ruleForm.name.trim()) return
  await ruleStore.createProfile({
    name: ruleForm.name.trim(),
    description: ruleForm.description.trim(),
    wcag_level: ruleForm.wcag_level,
    test_runner: ruleForm.test_runner,
    rules_json: { ...ruleForm.toggles },
  })
  ruleForm.name = ''
  ruleForm.description = ''
}
</script>

<template>
  <section class="settings-page">
    <header class="page-head">
      <h1>LLM Vault &amp; Rule Profile Settings</h1>
      <p>
        Configure Remote Cloud API keys (encrypted at rest via AES-256-GCM) or Local Ollama models.
        Model health checks use zero-token metadata endpoints (<code>/v1/models</code> &amp;
        <code>/api/tags</code>) so verifying availability burns <strong>0 credits</strong>.
      </p>
    </header>

    <div class="settings-grid">
      <div class="settings-card">
        <h2>1. Dual-Mode LLM Provider Vault</h2>

        <div class="preset-chips" role="group" aria-label="Quick provider presets">
          <button type="button" @click="applyPreset('ollama')">Ollama (Local)</button>
          <button type="button" @click="applyPreset('gemini')">Google Gemini</button>
          <button type="button" @click="applyPreset('openai')">OpenAI</button>
          <button type="button" @click="applyPreset('deepseek')">DeepSeek</button>
          <button type="button" @click="applyPreset('groq')">Groq</button>
        </div>

        <form class="stack-form" @submit.prevent="handleSaveLLM">
          <div class="two-col">
            <div class="f-field">
              <label for="llm-label">Configuration Label</label>
              <input id="llm-label" v-model="llmForm.label" type="text" required />
            </div>

            <div class="f-field">
              <label for="llm-mode">Execution Mode</label>
              <select id="llm-mode" v-model="llmForm.provider_type">
                <option value="local_ollama">Local Ollama / Private Runner</option>
                <option value="remote_api">Remote API (BYOK)</option>
                <option value="offline_ast">Offline Tree-sitter AST Engine</option>
              </select>
            </div>
          </div>

          <div class="two-col">
            <div class="f-field">
              <label for="llm-prov">Provider Identifier</label>
              <input id="llm-prov" v-model="llmForm.provider_name" type="text" required />
            </div>

            <div class="f-field">
              <label for="llm-url">OpenAI-Compatible Base URL</label>
              <input id="llm-url" v-model="llmForm.base_url" type="text" required />
            </div>
          </div>

          <div class="two-col">
            <div class="f-field">
              <label for="llm-model">Model Name</label>
              <select
                v-if="discoveredModels.length > 0"
                id="llm-model"
                v-model="llmForm.model_name"
              >
                <option v-for="m in discoveredModels" :key="m" :value="m">{{ m }}</option>
              </select>
              <input v-else id="llm-model" v-model="llmForm.model_name" type="text" required />
            </div>

            <div v-if="llmForm.provider_type === 'remote_api'" class="f-field">
              <label for="llm-key">API Key (Encrypted with AES-256-GCM)</label>
              <input
                id="llm-key"
                v-model="llmForm.api_key"
                type="password"
                required
                placeholder="sk-... or AIza..."
              />
            </div>
          </div>

          <label class="checkbox-row">
            <input v-model="llmForm.is_default" type="checkbox" />
            <span>Set as default LLM configuration for new audits</span>
          </label>

          <div class="btn-row">
            <button
              type="button"
              class="secondary-btn"
              :disabled="llmStore.testing"
              @click="handleTestFormConnection"
            >
              {{
                llmStore.testing
                  ? 'Verifying (0 Credits)...'
                  : llmForm.provider_type === 'local_ollama'
                    ? 'Verify & Discover Ollama Models (0 Credits)'
                    : 'Verify Key & Model Availability (0 Credits)'
              }}
            </button>
            <button type="submit" class="primary-btn" :disabled="llmStore.loading">
              Save Configuration
            </button>
          </div>
        </form>

        <div
          v-if="llmStore.lastTestResult"
          class="test-result-box"
          :class="{
            ok: llmStore.lastTestResult.ok && (llmStore.lastTestResult.model_available ?? true),
            fail: !llmStore.lastTestResult.ok || !(llmStore.lastTestResult.model_available ?? true),
          }"
          role="status"
        >
          <strong>
            {{
              llmStore.lastTestResult.ok && (llmStore.lastTestResult.model_available ?? true)
                ? 'Active:'
                : 'Inactive:'
            }}
          </strong>
          {{ llmStore.lastTestResult.message }}
          <span v-if="llmStore.lastTestResult.latency_ms">
            ({{ llmStore.lastTestResult.latency_ms }} ms)
          </span>
        </div>

        <div v-if="llmNotice" class="ok-banner" role="status">{{ llmNotice }}</div>
        <div v-if="llmStore.error" class="err-banner" role="alert">{{ llmStore.error }}</div>

        <div class="saved-header-row">
          <h3>Saved LLM Configurations</h3>
          <button
            type="button"
            class="secondary-btn small-btn"
            :disabled="llmStore.checkingStatuses"
            @click="llmStore.refreshAllStatuses()"
          >
            {{ llmStore.checkingStatuses ? 'Checking...' : '↻ Refresh All Statuses (0 Credits)' }}
          </button>
        </div>

        <div v-if="llmStore.configs.length === 0" class="muted-note">
          No saved LLM configurations yet. Unconfigured cloud providers appear faded in the
          Workspace selector until you save a key here.
        </div>
        <ul v-else class="saved-list">
          <li
            v-for="cfg in llmStore.configs"
            :key="cfg.id"
            :class="{
              'faded-row':
                llmStore.statusByConfigId[cfg.id] &&
                llmStore.statusByConfigId[cfg.id]?.status !== 'active',
            }"
          >
            <div>
              <div class="cfg-top-line">
                <strong>{{ cfg.label }}</strong>
                <span v-if="cfg.is_default" class="def-badge">Default</span>
                <span
                  v-if="llmStore.statusByConfigId[cfg.id]"
                  class="health-badge"
                  :class="
                    llmStore.statusByConfigId[cfg.id]?.status === 'active'
                      ? 'is-active'
                      : 'is-inactive'
                  "
                >
                  {{
                    llmStore.statusByConfigId[cfg.id]?.status === 'active' ? '● Active' : '○ Inactive'
                  }}
                </span>
              </div>
              <div class="sub-meta">
                {{ cfg.provider_name }} &bull; <code>{{ cfg.model_name }}</code>
                <span v-if="cfg.key_hint"> &bull; Key: <code>{{ cfg.key_hint }}</code></span>
              </div>
              <div v-if="llmStore.statusByConfigId[cfg.id]" class="health-reason">
                {{ llmStore.statusByConfigId[cfg.id]?.reason }}
              </div>
            </div>
            <div class="row-actions">
              <button type="button" @click="handleTestSavedConfig(cfg.id)">Verify</button>
              <button
                v-if="!cfg.is_default"
                type="button"
                @click="llmStore.setDefault(cfg.id)"
              >
                Make Default
              </button>
              <button type="button" class="danger" @click="llmStore.removeConfig(cfg.id)">
                Delete
              </button>
            </div>
          </li>
        </ul>
      </div>

      <div class="settings-card">
        <h2>2. WCAG &amp; Vue/TS Rule Profiles</h2>

        <form class="stack-form" @submit.prevent="handleCreateRuleProfile">
          <div class="f-field">
            <label for="rp-name">Custom Profile Name</label>
            <input
              id="rp-name"
              v-model="ruleForm.name"
              type="text"
              required
              placeholder="e.g. Design System Strict Gate"
            />
          </div>

          <div class="f-field">
            <label for="rp-desc">Description</label>
            <input
              id="rp-desc"
              v-model="ruleForm.description"
              type="text"
              placeholder="Optional notes for your team"
            />
          </div>

          <div class="two-col">
            <div class="f-field">
              <label for="rp-wcag">WCAG Conformance Level</label>
              <select id="rp-wcag" v-model="ruleForm.wcag_level">
                <option value="A">Level A</option>
                <option value="AA">Level AA (4.5:1 Contrast)</option>
                <option value="AAA">Level AAA (7.0:1 Contrast)</option>
              </select>
            </div>

            <div class="f-field">
              <label for="rp-runner">Generated Test Framework</label>
              <select id="rp-runner" v-model="ruleForm.test_runner">
                <option value="vitest">Vitest (@vue/test-utils)</option>
                <option value="jest">Jest (@jest/globals)</option>
              </select>
            </div>
          </div>

          <fieldset class="rules-fieldset">
            <legend>Active Static &amp; AI Rule Toggles</legend>
            <label v-for="rule in AVAILABLE_RULES" :key="rule.code" class="checkbox-row">
              <input v-model="ruleForm.toggles[rule.code]" type="checkbox" />
              <span><code>{{ rule.code }}</code> — {{ rule.label }}</span>
            </label>
          </fieldset>

          <button type="submit" class="primary-btn" :disabled="ruleStore.loading">
            Create Rule Profile
          </button>
        </form>

        <h3>Available Rule Profiles</h3>
        <ul class="saved-list">
          <li v-for="prof in ruleStore.profiles" :key="prof.id">
            <div>
              <strong>{{ prof.name }}</strong>
              <span v-if="prof.is_builtin" class="def-badge">System Preset</span>
              <div class="sub-meta">
                WCAG {{ prof.wcag_level }} &bull; {{ prof.test_runner }} &bull;
                {{ prof.description }}
              </div>
            </div>
            <div v-if="!prof.is_builtin" class="row-actions">
              <button type="button" class="danger" @click="ruleStore.deleteProfile(prof.id)">
                Delete
              </button>
            </div>
          </li>
        </ul>
      </div>
    </div>
  </section>
</template>

<style scoped lang="scss">
.settings-page {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
}

.page-head {
  h1 {
    margin: 0 0 0.35rem 0;
    font-size: 1.5rem;
    color: var(--text-primary);
  }

  p {
    margin: 0;
    color: var(--text-muted);
    font-size: 0.92rem;
    max-width: 820px;
  }
}

.settings-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1.25rem;
  align-items: start;

  @media (max-width: 980px) {
    grid-template-columns: minmax(0, 1fr);
  }
}

.settings-card {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.8rem;
  padding: 1.3rem;
  display: flex;
  flex-direction: column;
  gap: 1rem;

  h2 {
    margin: 0;
    font-size: 1.1rem;
    color: var(--text-primary);
  }

  h3 {
    margin: 0;
    font-size: 0.95rem;
    color: var(--text-secondary);
  }
}

.saved-header-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  margin-top: 0.3rem;
}

.preset-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;

  button {
    background: var(--bg-subtle);
    border: 1px solid var(--border-strong);
    color: var(--text-primary);
    font-size: 0.78rem;
    font-weight: 600;
    padding: 0.3rem 0.65rem;
    border-radius: 999px;
    cursor: pointer;

    &:hover {
      background: var(--bg-hover);
    }
  }
}

.stack-form {
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
}

.two-col {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.75rem;

  @media (max-width: 560px) {
    grid-template-columns: minmax(0, 1fr);
  }
}

.f-field {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;

  label {
    font-size: 0.78rem;
    font-weight: 700;
    color: var(--text-secondary);
  }

  input,
  select {
    padding: 0.5rem 0.65rem;
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    border-radius: 0.4rem;
    font-size: 0.88rem;
    color: var(--text-primary);
  }
}

.rules-fieldset {
  border: 1px solid var(--border-subtle);
  border-radius: 0.5rem;
  padding: 0.75rem 0.9rem;
  display: flex;
  flex-direction: column;
  gap: 0.45rem;

  legend {
    font-size: 0.78rem;
    font-weight: 700;
    color: var(--text-secondary);
    padding: 0 0.35rem;
  }
}

.checkbox-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.83rem;
  color: var(--text-primary);
  cursor: pointer;
}

.btn-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.6rem;
}

.primary-btn {
  background: var(--accent-primary);
  color: var(--accent-on-primary);
  border: none;
  border-radius: 0.45rem;
  padding: 0.55rem 1rem;
  font-weight: 700;
  font-size: 0.86rem;
  cursor: pointer;

  &:hover:not(:disabled) {
    background: var(--accent-primary-hover);
  }
}

.secondary-btn {
  background: var(--bg-surface);
  border: 1px solid var(--border-strong);
  color: var(--text-primary);
  border-radius: 0.45rem;
  padding: 0.55rem 0.9rem;
  font-weight: 600;
  font-size: 0.84rem;
  cursor: pointer;

  &.small-btn {
    padding: 0.3rem 0.65rem;
    font-size: 0.76rem;
  }

  &:hover:not(:disabled) {
    background: var(--bg-subtle);
  }
}

.test-result-box {
  padding: 0.65rem 0.85rem;
  border-radius: 0.45rem;
  font-size: 0.84rem;

  &.ok {
    background: var(--wcag-pill-bg);
    border: 1px solid var(--wcag-pill-border);
    color: var(--wcag-pill-text);
  }
  &.fail {
    background: var(--status-danger-bg);
    border: 1px solid var(--status-danger-border);
    color: var(--status-danger-text);
  }
}

.ok-banner {
  background: var(--wcag-pill-bg);
  border: 1px solid var(--wcag-pill-border);
  color: var(--wcag-pill-text);
  padding: 0.65rem 0.85rem;
  border-radius: 0.45rem;
  font-size: 0.84rem;
}

.err-banner {
  background: var(--status-danger-bg);
  border: 1px solid var(--status-danger-border);
  color: var(--status-danger-text);
  padding: 0.65rem 0.85rem;
  border-radius: 0.45rem;
  font-size: 0.84rem;
}

.saved-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.6rem;

  li {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.75rem;
    padding: 0.7rem 0.85rem;
    background: var(--bg-muted);
    border: 1px solid var(--border-subtle);
    border-radius: 0.5rem;
    font-size: 0.85rem;
    color: var(--text-primary);
    transition: opacity 0.15s ease;

    &.faded-row {
      opacity: 0.65;
      border-style: dashed;
    }
  }

  .sub-meta {
    font-size: 0.78rem;
    color: var(--text-muted);
    margin-top: 0.2rem;
  }
}

.cfg-top-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.4rem;
}

.health-badge {
  font-size: 0.68rem;
  font-weight: 700;
  padding: 0.1rem 0.45rem;
  border-radius: 999px;

  &.is-active {
    background: var(--status-pass-bg);
    color: var(--status-pass-text);
  }

  &.is-inactive {
    background: var(--status-danger-bg);
    color: var(--status-danger-text);
  }
}

.health-reason {
  margin-top: 0.25rem;
  font-size: 0.75rem;
  color: var(--text-secondary);
}

.def-badge {
  background: var(--accent-soft-bg);
  color: var(--accent-text);
  font-size: 0.7rem;
  font-weight: 700;
  padding: 0.1rem 0.45rem;
  border-radius: 999px;
}

.row-actions {
  display: flex;
  gap: 0.4rem;
  flex-shrink: 0;

  button {
    background: var(--bg-surface);
    border: 1px solid var(--border-strong);
    color: var(--text-primary);
    font-size: 0.76rem;
    font-weight: 600;
    padding: 0.25rem 0.55rem;
    border-radius: 0.35rem;
    cursor: pointer;

    &.danger {
      color: var(--status-danger-text);
      border-color: var(--status-danger-border);
    }
  }
}

.muted-note {
  font-size: 0.84rem;
  color: var(--text-muted);
}
</style>

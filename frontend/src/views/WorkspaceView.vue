<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import CodeEditor from '@/components/CodeEditor.vue'
import EngineSelector from '@/components/EngineSelector.vue'
import LiveProgressBanner from '@/components/LiveProgressBanner.vue'
import { useAuditStore } from '@/stores/auditStore'
import { useLLMSettingsStore } from '@/stores/llmSettingsStore'
import { useRuleStore } from '@/stores/ruleStore'
import type { FileType, ProviderType } from '@/api/types'

const SAMPLE_COMPONENT = `<template>
  <div class="checkout-card">
    <div v-if="isReady" class="card-body">
      <img :src="bannerUrl" class="hero-img" />
      <input type="email" v-model="customerEmail" placeholder="Customer email" />

      <ul class="line-items">
        <li v-for="item in items">{{ item.label }}</li>
      </ul>

      <div class="pay-action" @click="triggerCheckout">
        Complete Purchase
      </div>
    </div>
    <p v-else>Preparing cart...</p>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'

const { items, isReady } = defineProps<{
  items: any
  isReady?: boolean
}>()

const emit = defineEmits(['checkout', 'cancel'])

const { discountCode } = reactive({ discountCode: 'SAVE10' })
const customerEmail = ref('')
const bannerUrl = ref('/promo-banner.png')

function triggerCheckout(meta: any) {
  emit('checkout', { email: customerEmail.value, discountCode, meta })
}
<\/script>

<style lang="scss">
.pay-action {
  color: #9e9e9e;
  background-color: #ffffff;
  padding: 0.65rem 1rem;
  cursor: pointer;

  &:focus {
    outline: none;
  }
}
</style>
`

const router = useRouter()
const auditStore = useAuditStore()
const ruleStore = useRuleStore()
const llmStore = useLLMSettingsStore()

const componentName = ref('CheckoutCard.vue')
const fileType = ref<FileType>('vue_sfc')
const sourceCode = ref(SAMPLE_COMPONENT)
const selectedRuleProfileId = ref('')
const selectedLLMChoice = ref('offline_ast')
const dragOver = ref(false)
const localError = ref<string | null>(null)

// Ephemeral BYOK override with zero-credit verification state
const ephProviderType = ref<ProviderType>('remote_api')
const ephProviderName = ref('gemini')
const ephBaseUrl = ref('https://generativelanguage.googleapis.com/v1beta/openai')
const ephModelName = ref('gemini-2.5-flash')
const ephApiKey = ref('')
const ephVerifiedStatus = ref<'unverified' | 'active' | 'inactive'>('unverified')
const ephVerifyMessage = ref('')

const fileInputRef = ref<HTMLInputElement | null>(null)

watch([ephProviderType, ephBaseUrl, ephModelName, ephApiKey], () => {
  ephVerifiedStatus.value = 'unverified'
  ephVerifyMessage.value = ''
})

watch(ephProviderType, (nextMode) => {
  if (nextMode === 'local_ollama') {
    ephProviderName.value = 'ollama'
    ephBaseUrl.value = 'http://127.0.0.1:11434/v1'
    ephModelName.value = 'qwen2.5-coder:7b'
    ephApiKey.value = ''
  } else if (nextMode === 'remote_api') {
    ephProviderName.value = 'gemini'
    ephBaseUrl.value = 'https://generativelanguage.googleapis.com/v1beta/openai'
    ephModelName.value = 'gemini-2.5-flash'
  }
})

onMounted(async () => {
  await Promise.all([
    ruleStore.fetchProfiles(),
    llmStore.fetchConfigs(),
    llmStore.refreshAllStatuses(),
  ])
  if (ruleStore.defaultProfile && !selectedRuleProfileId.value) {
    selectedRuleProfileId.value = ruleStore.defaultProfile.id
  }

  // Prefer user's default config if active; otherwise prefer active Local Ollama or Offline AST
  const defItem = llmStore.providerStatuses.find((i) => i.is_default && i.status === 'active')
  const anyActiveSaved = llmStore.providerStatuses.find(
    (i) => i.config_id !== null && i.status === 'active',
  )
  const quickOllamaActive = llmStore.providerStatuses.find(
    (i) => i.id === 'local_ollama_quick' && i.status === 'active',
  )
  if (defItem) {
    selectedLLMChoice.value = defItem.id
  } else if (anyActiveSaved) {
    selectedLLMChoice.value = anyActiveSaved.id
  } else if (quickOllamaActive) {
    selectedLLMChoice.value = quickOllamaActive.id
  } else {
    selectedLLMChoice.value = 'offline_ast'
  }
})

const selectedStatusItem = computed(() =>
  llmStore.providerStatuses.find((it) => it.id === selectedLLMChoice.value) ?? null,
)

const isSelectedEngineUsable = computed(() => {
  if (selectedLLMChoice.value === 'ephemeral') {
    if (ephProviderType.value === 'remote_api' && !ephApiKey.value.trim()) {
      return false
    }
    return ephVerifiedStatus.value !== 'inactive'
  }
  if (!selectedStatusItem.value) return selectedLLMChoice.value === 'offline_ast'
  return selectedStatusItem.value.status === 'active'
})

const engineWarningMessage = computed<string | null>(() => {
  if (selectedLLMChoice.value === 'ephemeral') {
    if (ephProviderType.value === 'remote_api' && !ephApiKey.value.trim()) {
      return 'Enter an API key below (and optionally verify it at 0-credit cost) before running an audit.'
    }
    if (ephVerifiedStatus.value === 'inactive') {
      return ephVerifyMessage.value || 'This ephemeral configuration failed verification and cannot run.'
    }
    return null
  }
  const item = selectedStatusItem.value
  if (!item || item.status === 'active') return null
  return item.reason
})

const detectedExtensionHint = computed(() => {
  if (fileType.value === 'typescript') return '.ts'
  if (fileType.value === 'scss') return '.scss'
  return '.vue'
})

function syncTypeFromFilename(name: string): void {
  const lower = name.toLowerCase().trim()
  if (lower.endsWith('.ts')) fileType.value = 'typescript'
  else if (lower.endsWith('.scss') || lower.endsWith('.css')) fileType.value = 'scss'
  else if (lower.endsWith('.vue')) fileType.value = 'vue_sfc'
}

function loadSampleComponent(): void {
  componentName.value = 'CheckoutCard.vue'
  fileType.value = 'vue_sfc'
  sourceCode.value = SAMPLE_COMPONENT
  localError.value = null
}

async function ingestFile(file: File): Promise<void> {
  localError.value = null
  const lower = file.name.toLowerCase()
  if (!lower.endsWith('.vue') && !lower.endsWith('.ts') && !lower.endsWith('.scss')) {
    localError.value = 'Only .vue, .ts, and .scss files are supported.'
    return
  }
  componentName.value = file.name
  syncTypeFromFilename(file.name)
  sourceCode.value = await file.text()
}

function onFilePicked(e: Event): void {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  if (file) {
    void ingestFile(file)
  }
}

function onDrop(e: DragEvent): void {
  dragOver.value = false
  const file = e.dataTransfer?.files?.[0]
  if (file) {
    void ingestFile(file)
  }
}

async function handleVerifyEphemeral(): Promise<void> {
  const res = await llmStore.testConnection({
    provider_type: ephProviderType.value,
    provider_name: ephProviderName.value,
    base_url: ephBaseUrl.value,
    model_name: ephModelName.value,
    api_key: ephApiKey.value,
  })
  const ok = res.ok && (res.model_available ?? true)
  ephVerifiedStatus.value = ok ? 'active' : 'inactive'
  ephVerifyMessage.value = res.message
}

async function handleRunAudit(): Promise<void> {
  localError.value = null
  if (!isSelectedEngineUsable.value) {
    localError.value =
      engineWarningMessage.value ||
      'The selected analysis engine is inactive or unconfigured. Choose an active engine or configure it in Settings.'
    return
  }

  if (!sourceCode.value.trim()) {
    localError.value = 'Please paste or upload component code before running an audit.'
    return
  }

  let finalName = componentName.value.trim() || `Component${detectedExtensionHint.value}`
  if (!/\.(vue|ts|scss|css)$/i.test(finalName)) {
    finalName += detectedExtensionHint.value
  }

  try {
    const isQuickOllama = selectedLLMChoice.value === 'local_ollama_quick'
    const isEphemeral = selectedLLMChoice.value === 'ephemeral'
    const statusItem = selectedStatusItem.value
    const quickOllamaModel = statusItem?.model_name || 'qwen2.5-coder:7b'

    const engineLabel = isQuickOllama
      ? `Local LLM • ${quickOllamaModel}`
      : selectedLLMChoice.value === 'offline_ast'
        ? 'Deterministic AST Engine'
        : isEphemeral
          ? `${ephProviderType.value === 'local_ollama' ? 'Local LLM' : 'Remote API'} • ${ephModelName.value}`
          : statusItem
            ? `${statusItem.provider_type === 'local_ollama' ? 'Local LLM' : 'Remote API'} • ${statusItem.model_name}`
            : 'Hybrid AST + AI Pipeline'

    await auditStore.submitCodeAudit(
      {
        component_name: finalName,
        file_type: fileType.value,
        source_code: sourceCode.value,
        rule_profile_id: selectedRuleProfileId.value || undefined,
        llm_config_id: !isEphemeral && !isQuickOllama ? selectedLLMChoice.value : undefined,
        ephemeral_llm: isQuickOllama
          ? {
              provider_type: 'local_ollama',
              provider_name: 'ollama',
              base_url: 'http://127.0.0.1:11434/v1',
              model_name: quickOllamaModel,
            }
          : isEphemeral
            ? {
                provider_type: ephProviderType.value,
                provider_name: ephProviderName.value,
                base_url: ephBaseUrl.value,
                model_name: ephModelName.value,
                api_key: ephApiKey.value,
              }
            : undefined,
      },
      (completedId) => {
        void router.push(`/audits/${completedId}`)
      },
      engineLabel,
    )
  } catch (err) {
    localError.value = err instanceof Error ? err.message : 'Failed to start audit'
  }
}
</script>

<template>
  <section class="workspace-page">
    <header class="page-head">
      <div>
        <h1>Component Quality Gate Workspace</h1>
        <p>
          Drop or paste a Vue 3 (<code>.vue</code>), TypeScript (<code>.ts</code>), or SCSS
          (<code>.scss</code>) file to run Tree-sitter AST analysis, WCAG 2.1 checks, and Vitest /
          Jest scaffolding.
        </p>
      </div>
      <div class="head-actions">
        <button type="button" class="secondary-btn" @click="loadSampleComponent">
          Load Sample Defective SFC
        </button>
        <button type="button" class="secondary-btn" @click="fileInputRef?.click()">
          Upload File
        </button>
        <input
          ref="fileInputRef"
          type="file"
          accept=".vue,.ts,.scss"
          class="sr-only"
          aria-label="Upload component file"
          @change="onFilePicked"
        />
      </div>
    </header>

    <div v-if="localError || auditStore.error" class="error-banner" role="alert">
      {{ localError || auditStore.error }}
    </div>

    <LiveProgressBanner
      v-if="auditStore.submitting && auditStore.activeProgress"
      :progress="auditStore.activeProgress"
      :logs="auditStore.progressLogs"
      :engine-label="auditStore.activeEngineLabel"
    />

    <div class="workspace-grid">
      <div
        class="editor-column"
        :class="{ 'is-dragging': dragOver }"
        @dragover.prevent="dragOver = true"
        @dragleave.prevent="dragOver = false"
        @drop.prevent="onDrop"
      >
        <div class="editor-toolbar">
          <div class="toolbar-field">
            <label for="ws-filename">Component Filename</label>
            <input
              id="ws-filename"
              v-model="componentName"
              type="text"
              placeholder="PrimaryButton.vue"
              @blur="syncTypeFromFilename(componentName)"
            />
          </div>

          <div class="toolbar-field">
            <label for="ws-filetype">Language / Grammar</label>
            <select id="ws-filetype" v-model="fileType">
              <option value="vue_sfc">Vue 3 SFC (.vue)</option>
              <option value="typescript">TypeScript (.ts)</option>
              <option value="scss">SCSS Stylesheet (.scss)</option>
            </select>
          </div>
        </div>

        <CodeEditor
          v-model="sourceCode"
          :file-type="fileType"
          aria-label="Component source code input"
        />

        <p class="drop-hint">
          Tip: Drag &amp; drop any <code>.vue</code>, <code>.ts</code>, or <code>.scss</code> file
          directly onto the editor.
        </p>
      </div>

      <aside class="config-sidebar" aria-label="Audit execution settings">
        <div class="panel-card">
          <h2>Audit Configuration</h2>

          <div class="form-group">
            <label for="ws-rule-profile">Rule Profile &amp; Test Target</label>
            <select id="ws-rule-profile" v-model="selectedRuleProfileId">
              <option v-for="prof in ruleStore.profiles" :key="prof.id" :value="prof.id">
                {{ prof.name }} ({{ prof.wcag_level }} • {{ prof.test_runner }})
              </option>
            </select>
          </div>

          <div class="form-group">
            <div class="label-with-action">
              <span class="field-lbl">Analysis Engine / LLM Provider</span>
              <button
                type="button"
                class="refresh-link-btn"
                :disabled="llmStore.checkingStatuses"
                title="Zero-credit metadata check (/models & /api/tags)"
                @click="llmStore.refreshAllStatuses()"
              >
                {{ llmStore.checkingStatuses ? 'Checking...' : '↻ Verify (0 Credits)' }}
              </button>
            </div>

            <EngineSelector
              v-model="selectedLLMChoice"
              :items="llmStore.providerStatuses"
              :loading="llmStore.checkingStatuses"
            />
          </div>

          <div v-if="engineWarningMessage" class="engine-warning-box" role="alert">
            <strong>Engine Unavailable — Audit Blocked</strong>
            <p>{{ engineWarningMessage }}</p>
            <div class="warn-actions">
              <RouterLink
                v-if="selectedStatusItem?.status === 'unconfigured' || selectedStatusItem?.config_id"
                to="/settings"
                class="warn-link"
              >
                Configure in Settings &rarr;
              </RouterLink>
              <button
                type="button"
                class="warn-recheck-btn"
                :disabled="llmStore.checkingStatuses"
                @click="llmStore.refreshAllStatuses()"
              >
                Re-check Status (0 Credits)
              </button>
            </div>
          </div>

          <div v-if="selectedLLMChoice === 'ephemeral'" class="ephemeral-box">
            <div class="form-group">
              <label for="eph-type">Mode</label>
              <select id="eph-type" v-model="ephProviderType">
                <option value="remote_api">Remote Cloud API (BYOK)</option>
                <option value="local_ollama">Local Ollama</option>
              </select>
            </div>

            <div class="form-group">
              <label for="eph-url">Base URL</label>
              <input id="eph-url" v-model="ephBaseUrl" type="url" />
            </div>

            <div class="form-group">
              <label for="eph-model">Model Name</label>
              <input id="eph-model" v-model="ephModelName" type="text" />
            </div>

            <div v-if="ephProviderType === 'remote_api'" class="form-group">
              <label for="eph-key">Ephemeral API Key (not saved to DB)</label>
              <input
                id="eph-key"
                v-model="ephApiKey"
                type="password"
                placeholder="sk-... or AIza..."
              />
            </div>

            <button
              type="button"
              class="secondary-btn"
              :disabled="llmStore.testing"
              @click="handleVerifyEphemeral"
            >
              {{ llmStore.testing ? 'Checking...' : 'Verify Key & Model (0 Credits)' }}
            </button>

            <div
              v-if="ephVerifiedStatus === 'active'"
              class="eph-verified-ok"
              role="status"
            >
              {{ ephVerifyMessage }}
            </div>
          </div>

          <button
            type="button"
            class="run-audit-btn"
            :disabled="auditStore.submitting || !isSelectedEngineUsable"
            @click="handleRunAudit"
          >
            {{
              auditStore.submitting
                ? 'Running Audit Pipeline...'
                : !isSelectedEngineUsable
                  ? 'Selected Engine Unavailable'
                  : 'Run Component Audit'
            }}
          </button>

          <ul class="pipeline-checklist">
            <li>1. SFC Block Splitter &amp; Tree-sitter AST Extraction</li>
            <li>2. Deterministic WCAG 2.1 Contrast &amp; Keyboard Math</li>
            <li>3. Vue 3 Composition API &amp; TypeScript Best-Practice Audit</li>
            <li>4. Plain-Language Developer Explanations</li>
            <li>5. Runnable Vitest / Jest Test Skeleton</li>
          </ul>
        </div>
      </aside>
    </div>
  </section>
</template>

<style scoped lang="scss">
.workspace-page {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
}

.page-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 1rem;

  h1 {
    margin: 0 0 0.35rem 0;
    font-size: 1.5rem;
    color: var(--text-primary);
  }

  p {
    margin: 0;
    color: var(--text-muted);
    font-size: 0.92rem;
    max-width: 720px;
  }
}

.head-actions {
  display: flex;
  gap: 0.6rem;
  flex-wrap: wrap;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  border: 0;
}

.error-banner {
  background: var(--status-danger-bg);
  border: 1px solid var(--status-danger-border);
  color: var(--status-danger-text);
  padding: 0.75rem 1rem;
  border-radius: 0.5rem;
  font-size: 0.88rem;
}

.workspace-grid {
  display: grid;
  grid-template-columns: 1fr 360px;
  gap: 1.25rem;
  align-items: start;

  @media (max-width: 960px) {
    grid-template-columns: 1fr;
  }
}

.editor-column {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.8rem;
  padding: 1rem;
  transition: border-color 0.15s ease;

  &.is-dragging {
    border: 2px dashed var(--accent-focus);
    background: var(--accent-soft-bg);
  }
}

.editor-toolbar {
  display: grid;
  grid-template-columns: 1fr 220px;
  gap: 0.85rem;
  margin-bottom: 0.85rem;

  @media (max-width: 640px) {
    grid-template-columns: 1fr;
  }
}

.toolbar-field,
.form-group {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;

  label,
  .field-lbl {
    font-size: 0.8rem;
    font-weight: 700;
    color: var(--text-secondary);
  }

  input,
  select {
    padding: 0.5rem 0.65rem;
    border: 1px solid var(--input-border);
    border-radius: 0.4rem;
    font-size: 0.88rem;
    color: var(--text-primary);
    background: var(--input-bg);

    &:focus {
      outline: 2px solid var(--accent-focus);
      outline-offset: 1px;
    }
  }
}

.label-with-action {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.refresh-link-btn {
  background: none;
  border: none;
  padding: 0;
  color: var(--accent-text);
  font-size: 0.74rem;
  font-weight: 700;
  cursor: pointer;

  &:hover:not(:disabled) {
    text-decoration: underline;
  }

  &:disabled {
    opacity: 0.6;
    cursor: default;
  }
}

.engine-warning-box {
  background: var(--status-danger-bg);
  border: 1px solid var(--status-danger-border);
  color: var(--status-danger-text);
  border-radius: 0.55rem;
  padding: 0.75rem 0.85rem;
  font-size: 0.8rem;
  display: flex;
  flex-direction: column;
  gap: 0.45rem;

  p {
    margin: 0;
    line-height: 1.45;
  }
}

.warn-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin-top: 0.15rem;
}

.warn-link {
  color: inherit;
  font-weight: 700;
  text-decoration: underline;
}

.warn-recheck-btn {
  background: var(--bg-surface);
  border: 1px solid var(--status-danger-border);
  color: var(--text-primary);
  font-size: 0.73rem;
  font-weight: 600;
  padding: 0.22rem 0.55rem;
  border-radius: 0.35rem;
  cursor: pointer;
}

.eph-verified-ok {
  background: var(--status-pass-bg);
  border: 1px solid var(--status-pass-border);
  color: var(--status-pass-text);
  border-radius: 0.45rem;
  padding: 0.5rem 0.65rem;
  font-size: 0.78rem;
}

.drop-hint {
  margin: 0.6rem 0 0 0;
  font-size: 0.8rem;
  color: var(--text-muted);
}

.panel-card {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.8rem;
  padding: 1.2rem;
  display: flex;
  flex-direction: column;
  gap: 1rem;

  h2 {
    margin: 0;
    font-size: 1.05rem;
    color: var(--text-primary);
  }
}

.ephemeral-box {
  background: var(--bg-muted);
  border: 1px solid var(--border-subtle);
  border-radius: 0.5rem;
  padding: 0.8rem;
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
}

.secondary-btn {
  background: var(--bg-surface);
  border: 1px solid var(--border-strong);
  color: var(--text-primary);
  font-weight: 600;
  font-size: 0.85rem;
  padding: 0.5rem 0.85rem;
  border-radius: 0.45rem;
  cursor: pointer;

  &:hover {
    background: var(--bg-subtle);
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }
}

.run-audit-btn {
  background: var(--accent-primary);
  color: var(--accent-on-primary);
  border: none;
  border-radius: 0.5rem;
  padding: 0.75rem 1rem;
  font-size: 0.95rem;
  font-weight: 700;
  cursor: pointer;

  &:hover:not(:disabled) {
    background: var(--accent-primary-hover);
  }

  &:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }
}

.pipeline-checklist {
  margin: 0;
  padding-left: 1.1rem;
  font-size: 0.8rem;
  color: var(--text-muted);
  line-height: 1.65;
}
</style>

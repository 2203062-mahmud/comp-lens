<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import CodeEditor from '@/components/CodeEditor.vue'
import EngineSelector from '@/components/EngineSelector.vue'
import LiveProgressBanner from '@/components/LiveProgressBanner.vue'
import { api } from '@/api/client'
import { useAuditStore } from '@/stores/auditStore'
import { useLLMSettingsStore } from '@/stores/llmSettingsStore'
import { useRuleStore } from '@/stores/ruleStore'
import type { FileType, ProviderType, SourceCheckResult } from '@/api/types'

const router = useRouter()
const auditStore = useAuditStore()
const ruleStore = useRuleStore()
const llmStore = useLLMSettingsStore()

const componentName = ref('')
const sourceCode = ref('')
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

// ---- Code check: the audit stays disabled until the current code has passed it. ----
type CheckState = 'empty' | 'checking' | 'passed' | 'failed' | 'unavailable'

const MIN_LOADING_MS = 700
const TYPING_DEBOUNCE_MS = 500
const MAX_SOURCE_BYTES = 512 * 1024
const LANGUAGES: Record<FileType, { label: string; ext: string }> = {
  vue_sfc: { label: 'Vue component', ext: '.vue' },
  typescript: { label: 'TypeScript', ext: '.ts' },
  scss: { label: 'SCSS / CSS', ext: '.scss' },
}

const checkState = ref<CheckState>('empty')
const checkResult = ref<SourceCheckResult | null>(null)
const checkError = ref('')
const scanning = ref(false)
const editorRef = ref<InstanceType<typeof CodeEditor> | null>(null)

let checkTimer: ReturnType<typeof setTimeout> | null = null
let checkSequence = 0
let showScanNext = false

const fileType = computed<FileType>(() => checkResult.value?.file_type ?? 'vue_sfc')
const language = computed(() =>
  checkResult.value?.file_type ? LANGUAGES[checkResult.value.file_type] : null,
)
const errorLines = computed(() =>
  checkState.value === 'failed'
    ? (checkResult.value?.issues ?? []).flatMap((i) => (i.line_start ? [i.line_start] : []))
    : [],
)

function cancelPendingCheck(): void {
  if (checkTimer) clearTimeout(checkTimer)
  checkTimer = null
  checkSequence += 1
}

async function runCheck(): Promise<void> {
  const sequence = checkSequence
  const started = Date.now()
  let result: SourceCheckResult | null = null
  let failure = ''
  try {
    result = await api.checkSource(componentName.value.trim(), sourceCode.value)
  } catch (err) {
    failure = err instanceof Error ? err.message : 'Request failed'
  }
  // After an upload or paste, keep the loading screen up long enough to be readable.
  const remaining = MIN_LOADING_MS - (Date.now() - started)
  if (scanning.value && remaining > 0) {
    await new Promise((resolve) => setTimeout(resolve, remaining))
  }
  if (sequence !== checkSequence) return
  scanning.value = false
  checkResult.value = result
  checkError.value = failure
  checkState.value = !result ? 'unavailable' : result.valid ? 'passed' : 'failed'
}

function scheduleCheck(delay: number): void {
  cancelPendingCheck()
  if (!sourceCode.value.trim()) {
    checkState.value = 'empty'
    checkResult.value = null
    scanning.value = false
    showScanNext = false
    return
  }
  if (showScanNext) {
    scanning.value = true
    showScanNext = false
    delay = 0
  }
  checkState.value = 'checking'
  checkTimer = setTimeout(() => void runCheck(), delay)
}

watch([sourceCode, componentName], () => scheduleCheck(TYPING_DEBOUNCE_MS), { flush: 'sync' })
onBeforeUnmount(cancelPendingCheck)

function onPaste(): void {
  // The paste event fires before the text is inserted, so the next change starts the scan.
  showScanNext = true
}

function clearCode(): void {
  localError.value = null
  componentName.value = ''
  sourceCode.value = ''
}

async function ingestFile(file: File): Promise<void> {
  localError.value = null
  if (!/\.(vue|ts|scss|css)$/i.test(file.name)) {
    localError.value = `"${file.name}" is not supported. Upload a .vue, .ts, .scss or .css file.`
    return
  }
  if (file.size > MAX_SOURCE_BYTES) {
    localError.value = `"${file.name}" is larger than the 512 KB limit.`
    return
  }
  const text = await file.text()
  if (!text.trim()) {
    localError.value = `"${file.name}" is empty.`
    return
  }
  componentName.value = file.name
  sourceCode.value = text
  showScanNext = true
  scheduleCheck(0)
}

function onFilePicked(e: Event): void {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  if (file) {
    void ingestFile(file)
  }
  // Allows picking the same file again after fixing it on disk.
  input.value = ''
}

function onDrop(e: DragEvent): void {
  dragOver.value = false
  const file = e.dataTransfer?.files?.[0]
  if (file) {
    void ingestFile(file)
  }
}

const blockedReason = computed(() => {
  if (checkState.value === 'empty') return 'Add your code to continue.'
  if (checkState.value === 'checking') return 'Checking your code...'
  if (checkState.value === 'failed') return 'Fix the errors in your code first.'
  if (checkState.value === 'unavailable') return 'The code could not be checked.'
  if (!isSelectedEngineUsable.value) return 'The selected engine is unavailable.'
  return ''
})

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

  if (checkState.value !== 'passed') return

  const ext = LANGUAGES[fileType.value].ext
  let finalName = componentName.value.trim() || `Component${ext}`
  if (!/\.(vue|ts|scss|css)$/i.test(finalName)) {
    finalName += ext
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
    <div v-if="localError || auditStore.error" class="error-banner" role="alert">
      {{ localError || auditStore.error }}
    </div>

    <LiveProgressBanner
      v-if="auditStore.submitting && auditStore.activeProgress"
      :progress="auditStore.activeProgress"
      :logs="auditStore.progressLogs"
      :engine-label="auditStore.activeEngineLabel"
      :file-name="componentName || undefined"
    />

    <template v-else>
      <header class="page-head">
        <h1>New audit</h1>
        <p>Upload a file or paste its code. It is checked first, then you can run the audit.</p>
      </header>

      <div class="workspace-grid">
        <div
          class="editor-column"
          :class="[`state-${checkState}`, { 'is-dragging': dragOver }]"
          @dragover.prevent="dragOver = true"
          @dragleave.prevent="dragOver = false"
          @drop.prevent.capture="onDrop"
        >
          <div class="editor-toolbar">
            <input
              id="ws-filename"
              v-model="componentName"
              type="text"
              maxlength="150"
              placeholder="File name (optional)"
              aria-label="File name"
            />
            <span v-if="language" class="lang-badge">Detected: {{ language.label }}</span>
            <div class="toolbar-actions">
              <button type="button" class="secondary-btn" @click="fileInputRef?.click()">
                Upload file
              </button>
              <button v-if="sourceCode" type="button" class="secondary-btn" @click="clearCode">
                Clear
              </button>
            </div>
            <input
              ref="fileInputRef"
              type="file"
              accept=".vue,.ts,.scss,.css"
              class="sr-only"
              tabindex="-1"
              aria-label="Upload component file"
              @change="onFilePicked"
            />
          </div>

          <div class="editor-stage">
            <CodeEditor
              ref="editorRef"
              v-model="sourceCode"
              :file-type="fileType"
              :error-lines="errorLines"
              placeholder="Paste code or drop a file here"
              aria-label="Component source code input"
              @paste="onPaste"
            />
            <div v-if="scanning" class="scan-overlay" role="status">
              <span class="scan-spinner" aria-hidden="true" />
              <strong>Checking your code</strong>
              <span>Verifying the file, detecting the language and looking for syntax errors</span>
            </div>
          </div>

          <div class="check-strip" aria-live="polite">
            <template v-if="checkState === 'empty'">No code yet.</template>
            <template v-else-if="checkState === 'checking'">Checking...</template>
            <template v-else-if="checkState === 'passed'">
              ✓ No errors found · {{ language?.label }} · {{ checkResult?.line_count }} lines
            </template>
            <template v-else-if="checkState === 'unavailable'">
              Could not check the code: {{ checkError }}
              <button type="button" class="link-btn" @click="scheduleCheck(0)">Retry</button>
            </template>
            <template v-else>
              ✕ {{ checkResult?.issues.length }}
              {{ checkResult?.issues.length === 1 ? 'error' : 'errors' }} found. Fix
              {{ checkResult?.issues.length === 1 ? 'it' : 'them' }} to enable the audit.
            </template>
          </div>

          <ul v-if="checkState === 'failed'" class="issue-list">
            <li v-for="(issue, i) in checkResult?.issues" :key="i">
              <button type="button" @click="editorRef?.focusLine(issue.line_start ?? 1)">
                <span class="issue-line">Line {{ issue.line_start ?? 1 }}</span>
                <span class="issue-text">
                  <strong>{{ issue.title }}</strong>
                  <span v-if="issue.suggested_fix">{{ issue.suggested_fix }}</span>
                </span>
              </button>
            </li>
          </ul>
        </div>

        <aside class="config-sidebar" aria-label="Audit execution settings">
          <div class="panel-card">
            <h2>Audit settings</h2>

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
              :disabled="auditStore.submitting || Boolean(blockedReason)"
              @click="handleRunAudit"
            >
              Run audit
            </button>
            <p v-if="blockedReason" class="blocked-reason">{{ blockedReason }}</p>
          </div>
        </aside>
      </div>
    </template>
  </section>
</template>

<style scoped lang="scss">
.workspace-page {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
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
  grid-template-columns: minmax(0, 1fr) 360px;
  gap: 1.25rem;
  align-items: start;

  @media (max-width: 960px) {
    grid-template-columns: minmax(0, 1fr);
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

.page-head {
  h1 {
    margin: 0 0 0.25rem;
    font-size: 1.5rem;
    color: var(--text-primary);
  }

  p {
    margin: 0;
    color: var(--text-muted);
    font-size: 0.92rem;
  }
}

.editor-column {
  --editor-height: 460px;
  min-width: 0;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.8rem;
  overflow: hidden;

  &.state-passed {
    border-color: var(--status-pass-border);
  }

  &.state-failed {
    border-color: var(--status-danger-border);
  }

  &.is-dragging {
    border: 2px dashed var(--accent-focus);
    background: var(--accent-soft-bg);
  }

  :deep(.cm-wrapper) {
    border: none;
    border-radius: 0;
  }
}

.editor-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.6rem;
  padding: 0.7rem 0.85rem;
  border-bottom: 1px solid var(--border-subtle);

  input[type='text'] {
    flex: 1 1 12rem;
    min-width: 0;
    padding: 0.45rem 0.7rem;
    border-radius: 0.45rem;
    border: 1px solid var(--input-border);
    background: var(--input-bg);
    color: var(--text-primary);
    font: inherit;
    font-size: 0.85rem;
  }
}

.toolbar-actions {
  display: flex;
  gap: 0.5rem;
  margin-left: auto;
}

.lang-badge {
  font-size: 0.76rem;
  font-weight: 700;
  padding: 0.2rem 0.6rem;
  border-radius: 999px;
  background: var(--accent-soft-bg);
  color: var(--accent-text);
  white-space: nowrap;
}

.editor-stage {
  position: relative;
}

.scan-overlay {
  position: absolute;
  inset: 0;
  z-index: 5;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  padding: 1rem;
  text-align: center;
  background: color-mix(in srgb, var(--bg-surface) 90%, transparent);
  color: var(--text-primary);

  span:last-child {
    font-size: 0.82rem;
    color: var(--text-muted);
  }
}

.scan-spinner {
  width: 2.4rem;
  height: 2.4rem;
  border-radius: 50%;
  border: 3px solid var(--gauge-track);
  border-top-color: var(--accent-primary);
  animation: scan-spin 0.8s linear infinite;
}

@keyframes scan-spin {
  to {
    transform: rotate(360deg);
  }
}

.check-strip {
  padding: 0.65rem 0.95rem;
  border-top: 1px solid var(--border-subtle);
  font-size: 0.85rem;
  font-weight: 600;
  color: var(--text-muted);
  overflow-wrap: anywhere;

  .state-passed & {
    background: var(--status-pass-bg);
    color: var(--status-pass-text);
  }

  .state-failed &,
  .state-unavailable & {
    background: var(--status-danger-bg);
    color: var(--status-danger-text);
  }
}

.link-btn {
  background: none;
  border: none;
  padding: 0;
  margin-left: 0.5rem;
  font: inherit;
  text-decoration: underline;
  color: inherit;
  cursor: pointer;
}

.issue-list {
  list-style: none;
  margin: 0;
  padding: 0;
  max-height: 260px;
  overflow: auto;

  li + li {
    border-top: 1px solid var(--border-subtle);
  }

  button {
    width: 100%;
    display: flex;
    gap: 0.9rem;
    padding: 0.7rem 0.95rem;
    background: none;
    border: none;
    text-align: left;
    font: inherit;
    color: var(--text-primary);
    cursor: pointer;

    &:hover {
      background: var(--bg-subtle);
    }
  }
}

.issue-line {
  flex-shrink: 0;
  width: 4.5rem;
  font-size: 0.78rem;
  font-weight: 700;
  color: var(--status-danger-text);
}

.issue-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
  font-size: 0.85rem;
  overflow-wrap: anywhere;

  span {
    font-size: 0.78rem;
    color: var(--text-muted);
  }
}

.blocked-reason {
  margin: 0.5rem 0 0;
  text-align: center;
  font-size: 0.8rem;
  color: var(--text-muted);
}
</style>

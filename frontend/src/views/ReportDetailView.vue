<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, RouterLink } from 'vue-router'
import ExportMenu from '@/components/ExportMenu.vue'
import IssueCard from '@/components/IssueCard.vue'
import LiveProgressBanner from '@/components/LiveProgressBanner.vue'
import ScoreGauge from '@/components/ScoreGauge.vue'
import { useAuditStore } from '@/stores/auditStore'

const route = useRoute()
const auditStore = useAuditStore()

const activeTab = ref<'findings' | 'tests' | 'ast'>('findings')
const categoryFilter = ref<'all' | 'accessibility' | 'best_practice' | 'style'>('all')
const severityFilter = ref<string>('all')
const searchQuery = ref('')
const highlightedLine = ref<number | null>(null)
const copiedTests = ref(false)

const submissionId = computed(() => String(route.params.id))

onMounted(async () => {
  const detail = await auditStore.fetchAuditDetail(submissionId.value)
  if (
    detail &&
    detail.submission.status !== 'COMPLETED' &&
    detail.submission.status !== 'FAILED'
  ) {
    auditStore.trackSubmissionProgress(submissionId.value)
  }
})

onBeforeUnmount(() => {
  auditStore.stopLiveTracking()
})

const detail = computed(() => auditStore.currentDetail)
const report = computed(() => detail.value?.report ?? null)
const submission = computed(() => detail.value?.submission ?? null)

const filteredIssues = computed(() => {
  const list = detail.value?.issues ?? []
  const q = searchQuery.value.trim().toLowerCase()
  return list.filter((item) => {
    if (categoryFilter.value !== 'all' && item.category !== categoryFilter.value) return false
    if (severityFilter.value !== 'all' && item.severity !== severityFilter.value) return false
    if (
      q &&
      !item.title.toLowerCase().includes(q) &&
      !item.rule_code.toLowerCase().includes(q) &&
      !(item.wcag_criterion ?? '').toLowerCase().includes(q)
    ) {
      return false
    }
    return true
  })
})

const sourceLines = computed(() => (submission.value?.source_code ?? '').split('\n'))

const formattedAST = computed(() =>
  report.value ? JSON.stringify(report.value.ast_ir_json, null, 2) : '{}',
)

function handleJumpToLine(line: number): void {
  highlightedLine.value = line
  activeTab.value = 'ast'
}

async function copyTestCode(): Promise<void> {
  if (!report.value?.generated_test_code) return
  await navigator.clipboard?.writeText(report.value.generated_test_code)
  copiedTests.value = true
  setTimeout(() => {
    copiedTests.value = false
  }, 1800)
}

function downloadTestSpec(): void {
  if (!report.value || !submission.value) return
  const baseName = submission.value.component_name.replace(/\.(vue|ts|scss)$/i, '')
  const blob = new Blob([report.value.generated_test_code], { type: 'text/typescript' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `${baseName}.spec.ts`
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

async function handleExport(format: 'html' | 'pdf'): Promise<void> {
  if (!submission.value) return
  await auditStore.exportReport(submission.value.id, format, submission.value.component_name)
}
</script>

<template>
  <section class="report-page">
    <div class="breadcrumb-bar">
      <RouterLink to="/dashboard" class="back-link">&larr; Back to Audit History</RouterLink>
      <RouterLink to="/" class="back-link">+ New Component Audit</RouterLink>
    </div>

    <div v-if="auditStore.error" class="error-banner" role="alert">
      {{ auditStore.error }}
    </div>

    <div v-if="auditStore.loading && !submission" class="loading-box">Loading audit report...</div>

    <template v-else-if="submission">
      <header class="report-header">
        <div>
          <div class="meta-pills">
            <span class="status-pill" :class="`st-${submission.status.toLowerCase()}`">
              {{ submission.status }}
            </span>
            <span class="meta-chip">{{ submission.file_type }}</span>
            <span v-if="report" class="meta-chip">
              {{ report.llm_provider_used }} / {{ report.llm_model_used }}
            </span>
            <span v-if="report" class="meta-chip">{{ report.processing_time_ms }} ms</span>
          </div>
          <h1>{{ submission.component_name }}</h1>
        </div>

        <ExportMenu
          v-if="report"
          :exporting-format="auditStore.exportingFormat"
          @export="handleExport"
        />
      </header>

      <LiveProgressBanner
        v-if="
          submission.status !== 'COMPLETED' &&
          submission.status !== 'FAILED' &&
          auditStore.activeProgress
        "
        :progress="auditStore.activeProgress"
        :logs="auditStore.progressLogs"
        :engine-label="auditStore.activeEngineLabel"
      />

      <div v-if="submission.status === 'FAILED'" class="error-banner" role="alert">
        Audit failed: {{ submission.error_message || 'Unknown error' }}
      </div>

      <template v-if="report">
        <div class="gauges-grid">
          <ScoreGauge
            label="Overall Quality Gate"
            :score="report.overall_score"
            subtitle="Weighted WCAG + Vue/TS score"
          />
          <ScoreGauge
            label="WCAG 2.1 Accessibility"
            :score="report.accessibility_score"
            subtitle="Keyboard, ARIA, labels & contrast"
          />
          <ScoreGauge
            label="Vue 3 & TS Best Practices"
            :score="report.best_practice_score"
            subtitle="Reactivity, props typing & styles"
          />
        </div>

        <div class="summary-card">
          <pre class="summary-md">{{ report.summary_markdown }}</pre>
        </div>

        <div class="tabs-bar" role="tablist" aria-label="Audit report sections">
          <button
            type="button"
            role="tab"
            :aria-selected="activeTab === 'findings'"
            :class="{ active: activeTab === 'findings' }"
            @click="activeTab = 'findings'"
          >
            Audit Findings ({{ detail?.issues.length ?? 0 }})
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="activeTab === 'tests'"
            :class="{ active: activeTab === 'tests' }"
            @click="activeTab = 'tests'"
          >
            {{ report.test_framework.toUpperCase() }} Unit Test Skeleton
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="activeTab === 'ast'"
            :class="{ active: activeTab === 'ast' }"
            @click="activeTab = 'ast'"
          >
            Source &amp; Tree-sitter AST IR
          </button>
        </div>

        <div v-if="activeTab === 'findings'" class="findings-section">
          <div class="filters-row">
            <div class="filter-field">
              <label for="flt-category">Category</label>
              <select id="flt-category" v-model="categoryFilter">
                <option value="all">All Categories</option>
                <option value="accessibility">WCAG Accessibility</option>
                <option value="best_practice">Vue / TS Best Practices</option>
                <option value="style">Styles &amp; Scoping</option>
              </select>
            </div>

            <div class="filter-field">
              <label for="flt-severity">Severity</label>
              <select id="flt-severity" v-model="severityFilter">
                <option value="all">All Severities</option>
                <option value="critical">Critical</option>
                <option value="high">High</option>
                <option value="medium">Medium</option>
                <option value="low">Low</option>
                <option value="info">Info</option>
              </select>
            </div>

            <div class="filter-field search-grow">
              <label for="flt-search">Filter by Rule, Title, or WCAG Criterion</label>
              <input
                id="flt-search"
                v-model="searchQuery"
                type="search"
                placeholder="e.g. WCAG-1.4.3, props, v-for..."
              />
            </div>
          </div>

          <div v-if="filteredIssues.length === 0" class="empty-state">
            No findings match the current filter criteria.
          </div>

          <div v-else class="issues-stack">
            <IssueCard
              v-for="iss in filteredIssues"
              :key="iss.id"
              :issue="iss"
              @jump-to-line="handleJumpToLine"
            />
          </div>
        </div>

        <div v-else-if="activeTab === 'tests'" class="test-section">
          <div class="code-toolbar">
            <div>
              <strong>Generated {{ report.test_framework }} Spec</strong>
              <span class="sub-note">Ready for <code>@vue/test-utils</code></span>
            </div>
            <div class="toolbar-btns">
              <button type="button" class="action-btn" @click="copyTestCode">
                {{ copiedTests ? 'Copied!' : 'Copy Spec Code' }}
              </button>
              <button type="button" class="action-btn primary" @click="downloadTestSpec">
                Download .spec.ts
              </button>
            </div>
          </div>
          <pre class="dark-code"><code>{{ report.generated_test_code }}</code></pre>
        </div>

        <div v-else class="ast-grid">
          <div class="source-pane">
            <h3>Submitted Source Code</h3>
            <div class="numbered-source">
              <div
                v-for="(lineText, idx) in sourceLines"
                :key="idx"
                class="src-line"
                :class="{ highlighted: highlightedLine === idx + 1 }"
              >
                <span class="ln">{{ idx + 1 }}</span>
                <span class="txt">{{ lineText || ' ' }}</span>
              </div>
            </div>
          </div>

          <div class="ir-pane">
            <h3>Deterministic Tree-sitter AST IR</h3>
            <pre class="dark-code"><code>{{ formattedAST }}</code></pre>
          </div>
        </div>
      </template>
    </template>
  </section>
</template>

<style scoped lang="scss">
.report-page {
  display: flex;
  flex-direction: column;
  gap: 1.2rem;
}

.breadcrumb-bar {
  display: flex;
  justify-content: space-between;
  font-size: 0.86rem;

  .back-link {
    color: var(--accent-text);
    text-decoration: none;
    font-weight: 600;

    &:hover {
      text-decoration: underline;
    }
  }
}

.report-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 1rem;

  h1 {
    margin: 0.45rem 0 0 0;
    font-size: 1.55rem;
    color: var(--text-primary);
  }
}

.meta-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
  align-items: center;
}

.status-pill {
  padding: 0.15rem 0.55rem;
  border-radius: 999px;
  font-size: 0.74rem;
  font-weight: 700;
  background: var(--bg-subtle);
  color: var(--text-primary);

  &.st-completed {
    background: var(--status-pass-bg);
    color: var(--status-pass-text);
  }
  &.st-failed {
    background: var(--status-danger-bg);
    color: var(--status-danger-text);
  }
}

.meta-chip {
  background: var(--bg-subtle);
  color: var(--text-secondary);
  border: 1px solid var(--border-subtle);
  padding: 0.15rem 0.55rem;
  border-radius: 0.35rem;
  font-size: 0.76rem;
  font-weight: 600;
}

.gauges-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 1rem;

  @media (max-width: 900px) {
    grid-template-columns: 1fr;
  }
}

.summary-card {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-left: 4px solid var(--accent-primary);
  border-radius: 0.6rem;
  padding: 0.95rem 1.2rem;

  .summary-md {
    margin: 0;
    white-space: pre-wrap;
    font-family: inherit;
    font-size: 0.9rem;
    line-height: 1.55;
    color: var(--text-primary);
  }
}

.tabs-bar {
  display: flex;
  gap: 0.5rem;
  border-bottom: 1px solid var(--border-strong);
  padding-bottom: 0.5rem;
  flex-wrap: wrap;

  button {
    background: transparent;
    border: 1px solid transparent;
    padding: 0.5rem 0.95rem;
    border-radius: 0.45rem;
    font-weight: 600;
    font-size: 0.88rem;
    color: var(--text-secondary);
    cursor: pointer;

    &:hover {
      color: var(--text-primary);
    }

    &.active {
      background: var(--tab-active-bg);
      color: var(--tab-active-text);
    }

    &:focus-visible {
      outline: 2px solid var(--accent-focus);
      outline-offset: 2px;
    }
  }
}

.filters-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.85rem;
  margin-bottom: 1rem;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.65rem;
  padding: 0.85rem 1rem;
}

.filter-field {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;

  &.search-grow {
    flex: 1;
    min-width: 220px;
  }

  label {
    font-size: 0.76rem;
    font-weight: 700;
    color: var(--text-secondary);
  }

  select,
  input {
    padding: 0.45rem 0.65rem;
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    border-radius: 0.4rem;
    font-size: 0.86rem;
    color: var(--text-primary);
  }
}

.issues-stack {
  display: flex;
  flex-direction: column;
  gap: 0.9rem;
}

.empty-state,
.loading-box {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.65rem;
  padding: 2rem;
  text-align: center;
  color: var(--text-muted);
}

.error-banner {
  background: var(--status-danger-bg);
  border: 1px solid var(--status-danger-border);
  color: var(--status-danger-text);
  padding: 0.75rem 1rem;
  border-radius: 0.5rem;
}

.test-section {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.75rem;
  padding: 1rem 1.2rem;
}

.code-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.75rem;
  margin-bottom: 0.8rem;

  .sub-note {
    margin-left: 0.6rem;
    font-size: 0.82rem;
    color: var(--text-muted);
  }
}

.toolbar-btns {
  display: flex;
  gap: 0.5rem;
}

.action-btn {
  background: var(--bg-surface);
  border: 1px solid var(--border-strong);
  color: var(--text-primary);
  font-weight: 600;
  font-size: 0.82rem;
  padding: 0.4rem 0.8rem;
  border-radius: 0.4rem;
  cursor: pointer;

  &.primary {
    background: var(--accent-primary);
    border-color: var(--accent-primary);
    color: var(--accent-on-primary);
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }
}

.dark-code {
  margin: 0;
  background: var(--bg-code);
  color: var(--text-code);
  border: 1px solid var(--border-subtle);
  padding: 1rem;
  border-radius: 0.55rem;
  overflow-x: auto;
  font-size: 0.83rem;
  line-height: 1.5;
  max-height: 540px;
}

.ast-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 1rem;

  @media (max-width: 960px) {
    grid-template-columns: 1fr;
  }

  h3 {
    margin: 0 0 0.6rem 0;
    font-size: 0.96rem;
    color: var(--text-primary);
  }
}

.source-pane,
.ir-pane {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.7rem;
  padding: 1rem;
}

.numbered-source {
  background: var(--bg-code);
  color: var(--text-code);
  border: 1px solid var(--border-subtle);
  border-radius: 0.55rem;
  padding: 0.75rem 0;
  max-height: 540px;
  overflow: auto;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 0.8rem;
}

.src-line {
  display: flex;
  padding: 0.1rem 0.75rem;

  &.highlighted {
    background: rgba(250, 204, 21, 0.22);
    border-left: 3px solid #facc15;
  }

  .ln {
    width: 2.5rem;
    flex-shrink: 0;
    color: #94a3b8;
    user-select: none;
    text-align: right;
    padding-right: 0.75rem;
  }

  .txt {
    white-space: pre;
  }
}
</style>

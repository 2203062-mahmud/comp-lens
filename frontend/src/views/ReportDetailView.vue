<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, RouterLink } from 'vue-router'
import ExportMenu from '@/components/ExportMenu.vue'
import IssueCard from '@/components/IssueCard.vue'
import LiveProgressBanner from '@/components/LiveProgressBanner.vue'
import { useAuditStore } from '@/stores/auditStore'
import type { AuditIssue, SeverityLevel } from '@/api/types'

type Category = 'all' | 'accessibility' | 'best_practice' | 'style' | 'compilation_error'
type Severity = 'all' | SeverityLevel

const SEVERITIES: SeverityLevel[] = ['critical', 'high', 'medium', 'low', 'info']

const route = useRoute()
const auditStore = useAuditStore()

const activeTab = ref<'findings' | 'tests' | 'source'>('findings')
const categoryFilter = ref<Category>('all')
const severityFilter = ref<Severity>('all')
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
const allIssues = computed<AuditIssue[]>(() => detail.value?.issues ?? [])

const compileIssues = computed(() =>
  allIssues.value.filter((item) => item.category === 'compilation_error'),
)
const doesNotCompile = computed(() => compileIssues.value.length > 0)

const severityCounts = computed(() => {
  const counts: Record<SeverityLevel, number> = { critical: 0, high: 0, medium: 0, low: 0, info: 0 }
  for (const item of allIssues.value) {
    counts[item.severity] += 1
  }
  return counts
})

const verdict = computed(() => {
  if (!report.value) return null
  if (doesNotCompile.value) {
    return { tone: 'danger', label: 'Does not compile', hint: 'Fix the errors, then re-audit.' }
  }
  const score = report.value.overall_score
  if (score >= 85) return { tone: 'pass', label: 'Ready to ship', hint: 'Only minor items remain.' }
  if (score >= 60) return { tone: 'warn', label: 'Needs review', hint: 'Address the high-severity findings.' }
  return { tone: 'danger', label: 'Needs work', hint: 'Several serious issues block a quality gate.' }
})

const filteredIssues = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return allIssues.value.filter((item) => {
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

const hasActiveFilter = computed(
  () => categoryFilter.value !== 'all' || severityFilter.value !== 'all' || searchQuery.value.trim() !== '',
)

function clearFilters(): void {
  categoryFilter.value = 'all'
  severityFilter.value = 'all'
  searchQuery.value = ''
}

function toggleSeverity(sev: SeverityLevel): void {
  severityFilter.value = severityFilter.value === sev ? 'all' : sev
  activeTab.value = 'findings'
}

const CATEGORIES: { id: Exclude<Category, 'all'>; label: string }[] = [
  { id: 'compilation_error', label: 'Compilation errors' },
  { id: 'accessibility', label: 'Accessibility' },
  { id: 'best_practice', label: 'Vue & TypeScript' },
  { id: 'style', label: 'Styles' },
]

const categoryTabs = computed(() =>
  CATEGORIES.map((c) => ({
    ...c,
    count: allIssues.value.filter((i) => i.category === c.id).length,
  })).filter((c) => c.count > 0),
)

const groups = computed(() =>
  CATEGORIES.map((c) => ({
    ...c,
    issues: filteredIssues.value
      .filter((i) => i.category === c.id)
      .sort((x, y) => SEVERITIES.indexOf(x.severity) - SEVERITIES.indexOf(y.severity)),
  })).filter((g) => g.issues.length > 0),
)

const expandAll = ref(false)
const firstIssueId = computed(() => groups.value[0]?.issues[0]?.id)

// Generated summaries only repeat the scores and counts already on screen, so only
// free-form reviewer prose (written by a model) is worth showing.
const reviewerNote = computed(() => {
  const body = (report.value?.summary_markdown ?? '')
    .split('\n')
    .filter((line) => !line.startsWith('>'))
    .join('\n')
    .trim()
  if (body.includes('**Quality Gate Status:**') || body.startsWith('### Compilation Failed')) {
    return []
  }
  return body
    .replace(/^#{1,4}\s+/gm, '')
    .replace(/\*\*|`/g, '')
    .split(/\n{2,}/)
    .filter((p) => p.trim().length > 0)
})

const RING = 2 * Math.PI * 52

function tone(score: number): 'pass' | 'warn' | 'danger' {
  if (score >= 85) return 'pass'
  return score >= 60 ? 'warn' : 'danger'
}

const issueLines = computed(() => {
  const lines = new Set<number>()
  for (const item of allIssues.value) {
    if (item.line_start) lines.add(item.line_start)
  }
  return lines
})

const sourceLines = computed(() => (submission.value?.source_code ?? '').split('\n'))

const formattedAST = computed(() =>
  report.value ? JSON.stringify(report.value.ast_ir_json, null, 2) : '{}',
)

const FILE_TYPE_LABELS: Record<string, string> = {
  vue_sfc: 'Vue single-file component',
  typescript: 'TypeScript module',
  scss: 'SCSS stylesheet',
}

const fileTypeLabel = computed(() => {
  const ft = submission.value?.file_type ?? ''
  return FILE_TYPE_LABELS[ft] ?? ft
})

const createdLabel = computed(() => {
  const raw = report.value?.created_at ?? submission.value?.created_at
  if (!raw) return ''
  const d = new Date(raw)
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleString()
})

const processingLabel = computed(() => {
  const ms = report.value?.processing_time_ms
  if (ms == null) return ''
  return ms >= 1000 ? `${(ms / 1000).toFixed(1)} s` : `${ms} ms`
})

async function handleJumpToLine(line: number): Promise<void> {
  highlightedLine.value = line
  activeTab.value = 'source'
  await nextTick()
  document.getElementById(`src-line-${line}`)?.scrollIntoView?.({ block: 'center' })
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
  <section class="report">
    <nav class="crumbs" aria-label="Breadcrumb">
      <RouterLink to="/dashboard">&larr; Audit history</RouterLink>
      <RouterLink to="/">+ New audit</RouterLink>
    </nav>

    <div v-if="auditStore.error" class="banner" role="alert">{{ auditStore.error }}</div>
    <div v-if="auditStore.loading && !submission" class="empty card">Loading audit report...</div>

    <template v-else-if="submission">
      <header class="title-row">
        <div class="title-text">
          <p class="eyebrow">Audit report · {{ fileTypeLabel }}</p>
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

      <div v-if="submission.status === 'FAILED'" class="banner" role="alert">
        <strong>Audit failed.</strong> {{ submission.error_message || 'Unknown error' }}
      </div>

      <div v-if="report" class="layout">
        <aside class="sidebar" aria-label="Report overview">
          <section class="card score-card">
            <div v-if="doesNotCompile" class="no-score tone-danger" aria-hidden="true">!</div>
            <div
              v-else
              class="ring"
              :class="`tone-${tone(report.overall_score)}`"
              role="meter"
              aria-label="Overall quality score"
              aria-valuemin="0"
              aria-valuemax="100"
              :aria-valuenow="report.overall_score"
            >
              <svg viewBox="0 0 120 120" aria-hidden="true">
                <circle cx="60" cy="60" r="52" class="ring-track" />
                <circle
                  cx="60"
                  cy="60"
                  r="52"
                  class="ring-fill"
                  :stroke-dasharray="RING"
                  :stroke-dashoffset="RING * (1 - report.overall_score / 100)"
                />
              </svg>
              <div class="ring-text">
                <strong>{{ report.overall_score }}</strong>
                <span>out of 100</span>
              </div>
            </div>

            <div v-if="verdict" class="verdict" :class="`tone-${verdict.tone}`">
              <strong>{{ verdict.label }}</strong>
              <span>{{ verdict.hint }}</span>
            </div>

            <dl v-if="!doesNotCompile" class="meters">
              <div
                v-for="m in [
                  { label: 'Accessibility (WCAG)', score: report.accessibility_score },
                  { label: 'Vue & TypeScript', score: report.best_practice_score },
                ]"
                :key="m.label"
                class="meter"
                :class="`tone-${tone(m.score)}`"
              >
                <dt>{{ m.label }}</dt>
                <dd>{{ m.score }}</dd>
                <div class="meter-track" aria-hidden="true">
                  <div class="meter-fill" :style="{ width: `${m.score}%` }" />
                </div>
              </div>
            </dl>
          </section>

          <section class="card">
            <h2>Findings by severity</h2>
            <ul class="sev-list">
              <li v-for="sev in SEVERITIES" :key="sev">
                <button
                  type="button"
                  :class="[`dot-${sev}`, { active: severityFilter === sev }]"
                  :aria-pressed="severityFilter === sev"
                  :disabled="severityCounts[sev] === 0"
                  @click="toggleSeverity(sev)"
                >
                  <span class="dot" aria-hidden="true" />
                  <span class="sev-name">{{ sev }}</span>
                  <strong>{{ severityCounts[sev] }}</strong>
                </button>
              </li>
            </ul>
          </section>

          <section class="card">
            <h2>Run details</h2>
            <dl class="facts">
              <dt>Engine</dt>
              <dd>{{ report.llm_provider_used }}</dd>
              <dt>Model</dt>
              <dd>{{ report.llm_model_used }}</dd>
              <dt>Duration</dt>
              <dd>{{ processingLabel }}</dd>
              <template v-if="createdLabel">
                <dt>Date</dt>
                <dd>{{ createdLabel }}</dd>
              </template>
              <dt>Length</dt>
              <dd>{{ sourceLines.length }} lines</dd>
            </dl>
          </section>
        </aside>

        <div class="content">
          <div v-if="doesNotCompile" class="banner" role="alert">
            <strong>This file does not compile.</strong>
            Fix the errors below, then
            <RouterLink to="/">upload the fixed file</RouterLink> and run a new audit.
          </div>

          <section v-if="reviewerNote.length" class="card note">
            <h2>Reviewer's note</h2>
            <p v-for="(para, i) in reviewerNote" :key="i">{{ para }}</p>
          </section>

          <div class="tabs" role="tablist" aria-label="Report sections">
            <button
              v-for="t in [
                { id: 'findings', label: `Findings (${allIssues.length})` },
                { id: 'tests', label: 'Unit tests' },
                { id: 'source', label: 'Source code' },
              ] as const"
              :key="t.id"
              type="button"
              role="tab"
              :aria-selected="activeTab === t.id"
              :class="{ active: activeTab === t.id }"
              @click="activeTab = t.id"
            >
              {{ t.label }}
            </button>
          </div>

          <template v-if="activeTab === 'findings'">
            <div class="toolbar">
              <div class="chips" role="group" aria-label="Filter by category">
                <button
                  type="button"
                  :class="{ active: categoryFilter === 'all' }"
                  @click="categoryFilter = 'all'"
                >
                  All
                </button>
                <button
                  v-for="c in categoryTabs"
                  :key="c.id"
                  type="button"
                  :class="{ active: categoryFilter === c.id }"
                  @click="categoryFilter = c.id"
                >
                  {{ c.label }} <span>{{ c.count }}</span>
                </button>
              </div>
              <input
                v-model="searchQuery"
                type="search"
                placeholder="Search findings"
                aria-label="Search findings"
              />
              <button type="button" class="text-btn" @click="expandAll = !expandAll">
                {{ expandAll ? 'Collapse all' : 'Expand all' }}
              </button>
            </div>

            <div v-if="groups.length === 0" class="empty card">
              <template v-if="allIssues.length === 0">No issues were found. Nice work.</template>
              <template v-else>
                No findings match.
                <button type="button" class="text-btn" @click="clearFilters">Clear filters</button>
              </template>
            </div>

            <section v-for="g in groups" :key="g.id" class="card group">
              <h2>
                {{ g.label }}
                <span>{{ g.issues.length }}</span>
              </h2>
              <IssueCard
                v-for="iss in g.issues"
                :key="iss.id"
                :issue="iss"
                :expanded="expandAll || iss.id === firstIssueId"
                @jump-to-line="handleJumpToLine"
              />
            </section>
          </template>

          <section v-else-if="activeTab === 'tests'" class="card">
            <header class="panel-head">
              <h2>Generated {{ report.test_framework }} spec</h2>
              <div class="actions">
                <button type="button" class="btn" @click="copyTestCode">
                  {{ copiedTests ? 'Copied' : 'Copy' }}
                </button>
                <button type="button" class="btn primary" @click="downloadTestSpec">
                  Download .spec.ts
                </button>
              </div>
            </header>
            <pre class="code-block"><code>{{ report.generated_test_code }}</code></pre>
          </section>

          <section v-else class="card">
            <header class="panel-head">
              <h2>Submitted source</h2>
              <span class="hint">Marked line numbers have findings</span>
            </header>
            <div class="source">
              <div
                v-for="(lineText, idx) in sourceLines"
                :id="`src-line-${idx + 1}`"
                :key="idx"
                class="src-line"
                :class="{ highlighted: highlightedLine === idx + 1, flagged: issueLines.has(idx + 1) }"
              >
                <span class="ln">{{ idx + 1 }}</span>
                <span class="txt">{{ lineText || ' ' }}</span>
              </div>
            </div>
            <details class="ast">
              <summary>Show raw analysis data (AST JSON)</summary>
              <pre class="code-block"><code>{{ formattedAST }}</code></pre>
            </details>
          </section>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped lang="scss">
.report {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  min-width: 0;
}

.crumbs {
  display: flex;
  justify-content: space-between;
  font-size: 0.85rem;
  font-weight: 600;
}

a {
  color: var(--accent-text);
  text-decoration: none;

  &:hover {
    text-decoration: underline;
  }
}

button {
  font: inherit;
  cursor: pointer;

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }

  &:disabled {
    cursor: default;
  }
}

.title-row {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  flex-wrap: wrap;
  gap: 0.75rem;

  h1 {
    margin: 0;
    font-size: 1.6rem;
    overflow-wrap: anywhere;
  }
}

.title-text {
  min-width: 0;
}

.eyebrow {
  margin: 0 0 0.15rem;
  font-size: 0.74rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.07em;
  color: var(--text-muted);
}

.layout {
  display: grid;
  grid-template-columns: 17rem minmax(0, 1fr);
  gap: 1.25rem;
  align-items: start;
}

.sidebar,
.content {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  min-width: 0;
}

.card {
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.8rem;
  padding: 1rem 1.1rem;
  min-width: 0;

  h2 {
    margin: 0 0 0.7rem;
    font-size: 0.82rem;
    font-weight: 700;
  }
}

.tone-pass {
  --tone: var(--status-pass-stroke);
  --tone-bg: var(--status-pass-bg);
  --tone-text: var(--status-pass-text);
}
.tone-warn {
  --tone: var(--status-warn-stroke);
  --tone-bg: var(--status-warn-bg);
  --tone-text: var(--status-warn-text);
}
.tone-danger {
  --tone: var(--status-danger-stroke);
  --tone-bg: var(--status-danger-bg);
  --tone-text: var(--status-danger-text);
}

.score-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.9rem;
}

.ring {
  position: relative;
  width: 9rem;
  height: 9rem;

  svg {
    width: 100%;
    height: 100%;
    transform: rotate(-90deg);
  }

  circle {
    fill: none;
    stroke-width: 11;
  }

  .ring-track {
    stroke: var(--gauge-track);
  }

  .ring-fill {
    stroke: var(--tone);
    stroke-linecap: round;
  }
}

.ring-text {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;

  strong {
    font-size: 2.4rem;
    line-height: 1;
  }

  span {
    font-size: 0.72rem;
    color: var(--text-muted);
  }
}

.no-score {
  width: 5rem;
  height: 5rem;
  border-radius: 50%;
  display: grid;
  place-items: center;
  font-size: 2.4rem;
  font-weight: 800;
  background: var(--tone-bg);
  color: var(--tone-text);
}

.verdict {
  align-self: stretch;
  display: flex;
  flex-direction: column;
  text-align: center;
  padding: 0.6rem 0.75rem;
  border-radius: 0.6rem;
  background: var(--tone-bg);
  color: var(--tone-text);

  span {
    font-size: 0.78rem;
  }
}

.meters {
  align-self: stretch;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.meter {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 0.3rem;
  font-size: 0.8rem;

  dd {
    margin: 0;
    font-weight: 800;
    color: var(--tone-text);
  }
}

.meter-track {
  grid-column: 1 / -1;
  height: 6px;
  border-radius: 999px;
  background: var(--gauge-track);
  overflow: hidden;
}

.meter-fill {
  height: 100%;
  background: var(--tone);
}

.sev-list {
  list-style: none;
  margin: 0;
  padding: 0;

  button {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 0.55rem;
    padding: 0.35rem 0.5rem;
    background: none;
    border: none;
    border-radius: 0.4rem;
    color: var(--text-primary);
    font-size: 0.84rem;

    &:hover:not(:disabled),
    &.active {
      background: var(--bg-subtle);
    }

    &.active {
      box-shadow: inset 0 0 0 1px var(--accent-focus);
    }

    &:disabled {
      opacity: 0.4;
    }

    strong {
      margin-left: auto;
    }
  }

  .sev-name {
    text-transform: capitalize;
  }

  .dot {
    width: 0.6rem;
    height: 0.6rem;
    border-radius: 50%;
    background: #64748b;
  }

  .dot-critical .dot {
    background: #ef4444;
  }
  .dot-high .dot {
    background: #f97316;
  }
  .dot-medium .dot {
    background: #eab308;
  }
  .dot-low .dot {
    background: #38bdf8;
  }
}

.facts {
  margin: 0;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 0.35rem 0.75rem;
  font-size: 0.8rem;

  dt {
    color: var(--text-muted);
  }

  dd {
    margin: 0;
    text-align: right;
    overflow-wrap: anywhere;
  }
}

.banner {
  background: var(--status-danger-bg);
  border: 1px solid var(--status-danger-border);
  color: var(--status-danger-text);
  border-radius: 0.7rem;
  padding: 0.8rem 1rem;
  font-size: 0.9rem;
}

.note p {
  margin: 0 0 0.5rem;
  font-size: 0.9rem;
  line-height: 1.6;
  color: var(--text-secondary);
  white-space: pre-line;
  overflow-wrap: anywhere;
}

.tabs {
  display: flex;
  gap: 1.25rem;
  border-bottom: 1px solid var(--border-strong);

  button {
    background: none;
    border: none;
    border-bottom: 3px solid transparent;
    padding: 0.5rem 0.1rem;
    font-weight: 600;
    font-size: 0.9rem;
    color: var(--text-muted);

    &.active {
      color: var(--text-primary);
      border-bottom-color: var(--accent-primary);
    }
  }
}

.toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.6rem;

  input {
    flex: 1 1 10rem;
    min-width: 0;
    padding: 0.45rem 0.7rem;
    border-radius: 0.5rem;
    border: 1px solid var(--input-border);
    background: var(--input-bg);
    color: var(--text-primary);
    font-size: 0.84rem;
  }
}

.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;

  button {
    padding: 0.35rem 0.75rem;
    border-radius: 999px;
    border: 1px solid var(--border-strong);
    background: var(--bg-surface);
    color: var(--text-secondary);
    font-size: 0.8rem;
    font-weight: 600;

    &.active {
      background: var(--tab-active-bg);
      border-color: var(--tab-active-bg);
      color: var(--tab-active-text);
    }
  }
}

.text-btn {
  background: none;
  border: none;
  padding: 0;
  color: var(--accent-text);
  font-size: 0.8rem;
  font-weight: 700;
}

.group {
  padding: 0;
  overflow: hidden;

  h2 {
    display: flex;
    justify-content: space-between;
    margin: 0;
    padding: 0.7rem 1rem;
    border-bottom: 1px solid var(--border-subtle);
    background: var(--bg-subtle);
  }
}

.empty {
  text-align: center;
  color: var(--text-muted);
  padding: 2rem;
}

.panel-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.75rem;
  margin-bottom: 0.75rem;

  h2 {
    margin: 0;
  }
}

.hint {
  font-size: 0.78rem;
  color: var(--text-muted);
}

.actions {
  display: flex;
  gap: 0.5rem;
}

.btn {
  padding: 0.4rem 0.8rem;
  border-radius: 0.45rem;
  border: 1px solid var(--border-strong);
  background: var(--bg-surface);
  color: var(--text-primary);
  font-size: 0.82rem;
  font-weight: 600;

  &.primary {
    background: var(--accent-primary);
    border-color: var(--accent-primary);
    color: var(--accent-on-primary);
  }
}

.code-block,
.source {
  margin: 0;
  background: var(--bg-code);
  color: var(--text-code);
  border-radius: 0.55rem;
  max-height: 560px;
  overflow: auto;
  font-size: 0.8rem;
  line-height: 1.55;
}

.code-block {
  padding: 0.9rem 1rem;
}

.source {
  padding: 0.6rem 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}

.src-line {
  display: flex;
  padding: 0 0.75rem;

  &.highlighted {
    background: rgba(250, 204, 21, 0.22);
  }

  .ln {
    width: 2.6rem;
    flex-shrink: 0;
    text-align: right;
    padding-right: 0.8rem;
    color: #94a3b8;
    user-select: none;
  }

  &.flagged .ln {
    color: #fca5a5;
    font-weight: 800;
    border-right: 2px solid #ef4444;
    margin-right: 0.6rem;
  }

  .txt {
    white-space: pre;
    flex: 1;
    min-width: 0;
  }
}

.ast {
  margin-top: 0.8rem;

  summary {
    cursor: pointer;
    font-size: 0.82rem;
    font-weight: 600;
    color: var(--accent-text);
    margin-bottom: 0.6rem;
  }
}

@media (min-width: 901px) {
  .sidebar {
    position: sticky;
    top: 1rem;
  }
}

@media (max-width: 900px) {
  .layout {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>

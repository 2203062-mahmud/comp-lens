<script setup lang="ts">
import { ref } from 'vue'
import type { AuditIssue } from '@/api/types'

const props = defineProps<{
  issue: AuditIssue
}>()

const emit = defineEmits<{
  jumpToLine: [line: number]
}>()

const copiedFix = ref(false)

async function copySuggestedFix(): Promise<void> {
  if (!props.issue.suggested_fix) return
  await navigator.clipboard?.writeText(props.issue.suggested_fix)
  copiedFix.value = true
  setTimeout(() => {
    copiedFix.value = false
  }, 1800)
}
</script>

<template>
  <article class="issue-card" :class="`sev-border-${issue.severity}`">
    <header class="issue-top">
      <div class="badges">
        <span class="sev-pill" :class="`sev-${issue.severity}`">{{ issue.severity }}</span>
        <span class="cat-pill">{{ issue.category.replace('_', ' ') }}</span>
        <code class="rule-code">{{ issue.rule_code }}</code>
        <span v-if="issue.wcag_criterion" class="wcag-pill">{{ issue.wcag_criterion }}</span>
      </div>

      <button
        v-if="issue.line_start"
        type="button"
        class="line-btn"
        @click="emit('jumpToLine', issue.line_start)"
      >
        Line {{ issue.line_start
        }}<template v-if="issue.line_end && issue.line_end !== issue.line_start"
          >–{{ issue.line_end }}</template
        >
      </button>
    </header>

    <h3 class="issue-title">{{ issue.title }}</h3>

    <div v-if="issue.code_snippet" class="code-panel">
      <div class="panel-caption">Flagged Source</div>
      <pre><code>{{ issue.code_snippet }}</code></pre>
    </div>

    <div class="rationale-callout">
      <strong>Why this matters (Developer Rationale):</strong>
      <p>{{ issue.rationale }}</p>
    </div>

    <div v-if="issue.suggested_fix" class="fix-panel">
      <div class="fix-header">
        <span class="panel-caption">Suggested Remediation</span>
        <button type="button" class="copy-btn" @click="copySuggestedFix">
          {{ copiedFix ? 'Copied!' : 'Copy Fix' }}
        </button>
      </div>
      <pre><code>{{ issue.suggested_fix }}</code></pre>
    </div>
  </article>
</template>

<style scoped lang="scss">
.issue-card {
  background: var(--bg-surface);
  border: 1px solid var(--border-strong);
  border-left-width: 5px;
  border-radius: 0.65rem;
  padding: 1.1rem 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.sev-border-critical {
  border-left-color: #ef4444;
}
.sev-border-high {
  border-left-color: #f97316;
}
.sev-border-medium {
  border-left-color: #eab308;
}
.sev-border-low {
  border-left-color: #38bdf8;
}
.sev-border-info {
  border-left-color: #64748b;
}

.issue-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0.5rem;
}

.badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.45rem;
}

.sev-pill {
  padding: 0.15rem 0.55rem;
  border-radius: 999px;
  font-size: 0.72rem;
  font-weight: 700;
  text-transform: uppercase;
}

.sev-critical {
  background: var(--status-danger-bg);
  color: var(--status-danger-text);
}
.sev-high {
  background: var(--sev-high-bg);
  color: var(--sev-high-text);
}
.sev-medium {
  background: var(--status-warn-bg);
  color: var(--status-warn-text);
}
.sev-low {
  background: var(--sev-low-bg);
  color: var(--sev-low-text);
}
.sev-info {
  background: var(--bg-subtle);
  color: var(--text-secondary);
}

.cat-pill {
  background: var(--cat-pill-bg);
  color: var(--cat-pill-text);
  padding: 0.15rem 0.5rem;
  border-radius: 0.35rem;
  font-size: 0.75rem;
  font-weight: 600;
  text-transform: capitalize;
}

.rule-code {
  background: var(--bg-subtle);
  color: var(--text-primary);
  padding: 0.15rem 0.45rem;
  border-radius: 0.3rem;
  font-size: 0.76rem;
}

.wcag-pill {
  background: var(--wcag-pill-bg);
  color: var(--wcag-pill-text);
  border: 1px solid var(--wcag-pill-border);
  padding: 0.15rem 0.5rem;
  border-radius: 0.35rem;
  font-size: 0.75rem;
  font-weight: 600;
}

.line-btn {
  background: var(--bg-muted);
  border: 1px solid var(--border-strong);
  color: var(--text-primary);
  font-size: 0.78rem;
  font-weight: 600;
  padding: 0.25rem 0.6rem;
  border-radius: 0.35rem;
  cursor: pointer;

  &:hover {
    background: var(--bg-hover);
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }
}

.issue-title {
  margin: 0;
  font-size: 1rem;
  color: var(--text-primary);
}

.rationale-callout {
  background: var(--rationale-bg);
  border: 1px solid var(--rationale-border);
  border-radius: 0.5rem;
  padding: 0.7rem 0.9rem;
  color: var(--rationale-text);
  font-size: 0.88rem;

  p {
    margin: 0.3rem 0 0 0;
    line-height: 1.5;
  }
}

.code-panel,
.fix-panel {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;

  pre {
    margin: 0;
    background: var(--bg-code);
    color: var(--text-code);
    border: 1px solid var(--border-subtle);
    padding: 0.65rem 0.85rem;
    border-radius: 0.45rem;
    overflow-x: auto;
    font-size: 0.82rem;
    line-height: 1.45;
  }
}

.fix-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.panel-caption {
  font-size: 0.76rem;
  font-weight: 700;
  text-transform: uppercase;
  color: var(--text-muted);
}

.copy-btn {
  background: var(--accent-soft-bg);
  border: 1px solid var(--accent-soft-border);
  color: var(--accent-text);
  font-size: 0.76rem;
  font-weight: 600;
  padding: 0.2rem 0.55rem;
  border-radius: 0.35rem;
  cursor: pointer;

  &:hover {
    opacity: 0.9;
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }
}
</style>

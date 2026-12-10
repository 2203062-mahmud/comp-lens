<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { AuditIssue } from '@/api/types'

const props = defineProps<{
  issue: AuditIssue
  expanded?: boolean
}>()

const emit = defineEmits<{
  jumpToLine: [line: number]
}>()

const open = ref(Boolean(props.expanded))
watch(
  () => props.expanded,
  (value) => {
    open.value = Boolean(value)
  },
)

const copiedFix = ref(false)

const lineLabel = computed(() => {
  const { line_start: start, line_end: end } = props.issue
  if (!start) return ''
  return end && end !== start ? `Lines ${start}–${end}` : `Line ${start}`
})

// Findings carry markdown-style backticks; hide them in display (copy keeps the original).
const plain = (text: string | null) => (text ?? '').replace(/`/g, '')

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
  <article class="finding" :class="[`sev-${issue.severity}`, { open }]">
    <button type="button" class="row" :aria-expanded="open" @click="open = !open">
      <span class="sev-tag">{{ issue.severity }}</span>
      <span class="main">
        <span class="title">{{ plain(issue.title) }}</span>
        <span class="sub">
          {{ issue.rule_code }}
          <template v-if="issue.wcag_criterion"> · {{ issue.wcag_criterion }}</template>
        </span>
      </span>
      <span class="line">{{ lineLabel }}</span>
      <span class="chevron" aria-hidden="true">›</span>
    </button>

    <div v-show="open" class="body">
      <p class="why">{{ plain(issue.rationale) }}</p>

      <div v-if="issue.code_snippet || issue.suggested_fix" class="compare">
        <section v-if="issue.code_snippet" class="pane pane-before">
          <header>Your code</header>
          <pre><code>{{ issue.code_snippet }}</code></pre>
        </section>
        <section v-if="issue.suggested_fix" class="pane pane-after">
          <header>
            How to fix
            <button type="button" class="link" @click="copySuggestedFix">
              {{ copiedFix ? 'Copied' : 'Copy' }}
            </button>
          </header>
          <pre><code>{{ plain(issue.suggested_fix) }}</code></pre>
        </section>
      </div>

      <button
        v-if="issue.line_start"
        type="button"
        class="link line-btn"
        @click="emit('jumpToLine', issue.line_start)"
      >
        Show {{ lineLabel.toLowerCase() }} in source →
      </button>
    </div>
  </article>
</template>

<style scoped lang="scss">
.finding {
  --tone: var(--border-strong);
  --tone-bg: var(--bg-subtle);
  --tone-text: var(--text-secondary);
  border-bottom: 1px solid var(--border-subtle);
  min-width: 0;

  &:last-child {
    border-bottom: none;
  }

  &.sev-critical {
    --tone-bg: var(--status-danger-bg);
    --tone-text: var(--status-danger-text);
  }
  &.sev-high {
    --tone-bg: var(--sev-high-bg);
    --tone-text: var(--sev-high-text);
  }
  &.sev-medium {
    --tone-bg: var(--status-warn-bg);
    --tone-text: var(--status-warn-text);
  }
  &.sev-low {
    --tone-bg: var(--sev-low-bg);
    --tone-text: var(--sev-low-text);
  }

  &.open {
    background: var(--bg-muted);
  }
}

.row {
  width: 100%;
  display: grid;
  grid-template-columns: 5.5rem minmax(0, 1fr) auto 1rem;
  align-items: center;
  gap: 0.9rem;
  padding: 0.75rem 1rem;
  background: none;
  border: none;
  text-align: left;
  color: var(--text-primary);
  font: inherit;
  cursor: pointer;

  &:hover {
    background: var(--bg-subtle);
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: -2px;
  }
}

.sev-tag {
  justify-self: start;
  font-size: 0.68rem;
  font-weight: 800;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  padding: 0.2rem 0.5rem;
  border-radius: 0.35rem;
  background: var(--tone-bg);
  color: var(--tone-text);
}

.main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow-wrap: anywhere;
}

.title {
  font-size: 0.92rem;
  font-weight: 600;
}

.sub {
  font-size: 0.76rem;
  color: var(--text-muted);
}

.line {
  font-size: 0.78rem;
  color: var(--text-muted);
  white-space: nowrap;
}

.chevron {
  font-size: 1.2rem;
  color: var(--text-muted);
  transition: transform 0.15s ease;
}

.open .chevron {
  transform: rotate(90deg);
}

.body {
  padding: 0.2rem 1rem 1rem 7.4rem;
  display: flex;
  flex-direction: column;
  gap: 0.8rem;
  min-width: 0;
}

.why {
  margin: 0;
  font-size: 0.88rem;
  line-height: 1.6;
  color: var(--text-secondary);
  overflow-wrap: anywhere;
}

.compare {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 18rem), 1fr));
  gap: 0.75rem;
}

.pane {
  min-width: 0;
  border: 1px solid var(--border-subtle);
  border-radius: 0.55rem;
  overflow: hidden;
  background: var(--bg-surface);

  header {
    display: flex;
    justify-content: space-between;
    padding: 0.35rem 0.75rem;
    font-size: 0.74rem;
    font-weight: 700;
  }

  pre {
    margin: 0;
    padding: 0.7rem 0.75rem;
    background: var(--bg-code);
    color: var(--text-code);
    font-size: 0.8rem;
    line-height: 1.5;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
}

.pane-before header {
  background: var(--status-danger-bg);
  color: var(--status-danger-text);
}

.pane-after header {
  background: var(--status-pass-bg);
  color: var(--status-pass-text);
}

.link {
  background: none;
  border: none;
  padding: 0;
  font-size: 0.78rem;
  font-weight: 700;
  color: inherit;
  cursor: pointer;

  &:hover {
    text-decoration: underline;
  }
}

.line-btn {
  align-self: flex-start;
  color: var(--accent-text);
}

@media (max-width: 640px) {
  .row {
    grid-template-columns: minmax(0, 1fr) 1rem;
    gap: 0.35rem 0.6rem;
  }

  .sev-tag,
  .main,
  .line {
    grid-column: 1;
  }

  .chevron {
    grid-column: 2;
    grid-row: 1 / span 3;
  }

  .body {
    padding-left: 1rem;
  }
}
</style>

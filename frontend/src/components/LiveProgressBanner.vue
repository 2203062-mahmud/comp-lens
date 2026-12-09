<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { ProgressEvent } from '@/api/types'
import type { PipelineLogEntry } from '@/stores/auditStore'

const props = withDefaults(
  defineProps<{
    progress: ProgressEvent
    logs?: PipelineLogEntry[]
    engineLabel?: string
  }>(),
  {
    logs: () => [],
    engineLabel: 'Hybrid AST + AI Pipeline',
  },
)

interface PipelinePhaseSpec {
  id: string
  matchStages: string[]
  minPercent: number
  title: string
  description: string
}

const PHASES: PipelinePhaseSpec[] = [
  {
    id: 'init',
    matchStages: ['PENDING', 'INITIALIZING'],
    minPercent: 0,
    title: '1. Provider & Runtime Initialization',
    description: 'Verifying execution configuration, credentials, and model readiness.',
  },
  {
    id: 'parsing',
    matchStages: ['PARSING'],
    minPercent: 18,
    title: '2. SFC Splitting & Tree-sitter AST Extraction',
    description: 'Constructing line-mapped syntax trees for Template, TypeScript, and SCSS.',
  },
  {
    id: 'static',
    matchStages: ['STATIC_PRECHECK'],
    minPercent: 32,
    title: '3. Deterministic WCAG Luminance & Static Analysis',
    description: 'Evaluating exact sRGB color contrast ratios and baseline AST rule assertions.',
  },
  {
    id: 'reasoning',
    matchStages: ['WCAG_AUDIT', 'BEST_PRACTICES', 'ANALYZING'],
    minPercent: 45,
    title: '4. Semantic Accessibility & Vue/TS AI Reasoning',
    description: 'Auditing ARIA semantics, keyboard navigation, Vue 3 reactivity, and TS types.',
  },
  {
    id: 'tests',
    matchStages: ['TEST_GEN'],
    minPercent: 78,
    title: '5. Unit Test Specification Synthesis',
    description: 'Generating runnable Vitest / Jest (@vue/test-utils) scaffolding.',
  },
  {
    id: 'finalize',
    matchStages: ['FINALIZING', 'COMPLETED'],
    minPercent: 93,
    title: '6. Compliance Scoring & Report Persistence',
    description: 'Computing weighted quality scores and storing normalized audit artifacts.',
  },
]

const elapsedSeconds = ref(0)
let timerHandle: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  timerHandle = setInterval(() => {
    elapsedSeconds.value += 1
  }, 1000)
})

onBeforeUnmount(() => {
  if (timerHandle) {
    clearInterval(timerHandle)
    timerHandle = null
  }
})

const formattedElapsed = computed(() => {
  const mins = Math.floor(elapsedSeconds.value / 60)
  const secs = elapsedSeconds.value % 60
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`
})

const activePhaseIndex = computed(() => {
  const idxByStage = PHASES.findIndex((p) => p.matchStages.includes(props.progress.stage))
  if (idxByStage !== -1) return idxByStage
  let fallback = 0
  for (let i = 0; i < PHASES.length; i++) {
    if (props.progress.percent >= PHASES[i]!.minPercent) {
      fallback = i
    }
  }
  return fallback
})

function phaseState(index: number): 'done' | 'active' | 'pending' {
  if (props.progress.status === 'COMPLETED' || index < activePhaseIndex.value) {
    return 'done'
  }
  if (index === activePhaseIndex.value) {
    return 'active'
  }
  return 'pending'
}

const recentLogs = computed(() => props.logs.slice(-4))
</script>

<template>
  <section class="pipeline-monitor" role="status" aria-live="polite">
    <header class="monitor-header">
      <div class="header-left">
        <div class="title-row">
          <span class="pulse-dot" aria-hidden="true" />
          <strong class="monitor-title">Automated Component Audit Pipeline</strong>
          <span class="engine-badge">{{ engineLabel }}</span>
        </div>
        <p class="active-operation">{{ progress.message }}</p>
      </div>

      <div class="header-metrics">
        <div class="metric-box">
          <span class="metric-lbl">Elapsed</span>
          <code class="metric-val">{{ formattedElapsed }}</code>
        </div>
        <div class="metric-box">
          <span class="metric-lbl">Progress</span>
          <strong class="metric-val accent">{{ progress.percent }}%</strong>
        </div>
      </div>
    </header>

    <div
      class="progress-bar-track"
      role="progressbar"
      :aria-valuenow="progress.percent"
      aria-valuemin="0"
      aria-valuemax="100"
      aria-label="Audit pipeline completion percentage"
    >
      <div class="progress-bar-fill" :style="{ width: `${progress.percent}%` }" />
    </div>

    <ol class="phase-grid">
      <li
        v-for="(phase, idx) in PHASES"
        :key="phase.id"
        class="phase-item"
        :class="`is-${phaseState(idx)}`"
      >
        <div class="phase-icon" aria-hidden="true">
          <svg
            v-if="phaseState(idx) === 'done'"
            viewBox="0 0 20 20"
            width="15"
            height="15"
            fill="none"
            stroke="currentColor"
            stroke-width="2.4"
          >
            <path stroke-linecap="round" stroke-linejoin="round" d="M4.5 10.5l3.5 3.5 7.5-8" />
          </svg>
          <span v-else-if="phaseState(idx) === 'active'" class="spinner-ring" />
          <span v-else class="step-dot" />
        </div>

        <div class="phase-body">
          <div class="phase-top-line">
            <span class="phase-title">{{ phase.title }}</span>
            <span class="phase-state-label">
              {{
                phaseState(idx) === 'done'
                  ? 'Completed'
                  : phaseState(idx) === 'active'
                    ? 'In Progress'
                    : 'Queued'
              }}
            </span>
          </div>
          <p class="phase-desc">
            {{ phaseState(idx) === 'active' ? progress.message : phase.description }}
          </p>
        </div>
      </li>
    </ol>

    <div v-if="recentLogs.length > 0" class="telemetry-log" aria-label="Execution telemetry log">
      <div class="log-heading">Pipeline Execution Log</div>
      <div v-for="(entry, i) in recentLogs" :key="i" class="log-row">
        <code class="log-time">[{{ entry.timeLabel }}]</code>
        <code class="log-stage">{{ entry.stage }}</code>
        <span class="log-msg">{{ entry.message }}</span>
      </div>
    </div>
  </section>
</template>

<style scoped lang="scss">
.pipeline-monitor {
  background: var(--bg-surface);
  border: 1px solid var(--accent-soft-border);
  border-radius: 0.85rem;
  padding: 1.2rem 1.35rem;
  box-shadow: var(--shadow-card);
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.monitor-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 1rem;
}

.title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.55rem;
}

.pulse-dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: var(--accent-focus);
  box-shadow: 0 0 0 4px var(--accent-soft-bg);
  animation: pulse-glow 1.6s infinite ease-in-out;
}

.monitor-title {
  font-size: 1rem;
  color: var(--text-primary);
}

.engine-badge {
  background: var(--accent-soft-bg);
  border: 1px solid var(--accent-soft-border);
  color: var(--accent-text);
  font-size: 0.74rem;
  font-weight: 700;
  padding: 0.14rem 0.55rem;
  border-radius: 999px;
}

.active-operation {
  margin: 0.35rem 0 0 0;
  font-size: 0.88rem;
  color: var(--text-secondary);
}

.header-metrics {
  display: flex;
  gap: 0.75rem;
}

.metric-box {
  background: var(--bg-muted);
  border: 1px solid var(--border-subtle);
  border-radius: 0.5rem;
  padding: 0.35rem 0.7rem;
  display: flex;
  flex-direction: column;
  align-items: flex-end;

  .metric-lbl {
    font-size: 0.68rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: var(--text-muted);
  }

  .metric-val {
    font-size: 0.95rem;
    font-weight: 800;
    color: var(--text-primary);

    &.accent {
      color: var(--accent-text);
    }
  }
}

.progress-bar-track {
  height: 9px;
  background: var(--bg-subtle);
  border-radius: 999px;
  overflow: hidden;
}

.progress-bar-fill {
  height: 100%;
  background: linear-gradient(90deg, var(--accent-primary), var(--accent-focus));
  border-radius: 999px;
  transition: width 0.45s cubic-bezier(0.22, 1, 0.36, 1);
}

.phase-grid {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 0.65rem;

  @media (max-width: 860px) {
    grid-template-columns: 1fr;
  }
}

.phase-item {
  display: flex;
  align-items: flex-start;
  gap: 0.7rem;
  padding: 0.7rem 0.85rem;
  border-radius: 0.55rem;
  border: 1px solid var(--border-subtle);
  background: var(--bg-muted);
  transition:
    border-color 0.2s ease,
    background-color 0.2s ease;

  &.is-done {
    border-color: var(--status-pass-border);

    .phase-icon {
      background: var(--status-pass-bg);
      color: var(--status-pass-text);
    }

    .phase-state-label {
      color: var(--status-pass-text);
    }
  }

  &.is-active {
    border-color: var(--accent-soft-border);
    background: var(--accent-soft-bg);

    .phase-icon {
      background: var(--bg-surface);
      color: var(--accent-focus);
    }

    .phase-title {
      color: var(--text-primary);
    }

    .phase-state-label {
      color: var(--accent-text);
    }
  }

  &.is-pending {
    opacity: 0.68;

    .phase-icon {
      background: var(--bg-subtle);
    }

    .phase-state-label {
      color: var(--text-muted);
    }
  }
}

.phase-icon {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  margin-top: 0.1rem;
}

.spinner-ring {
  width: 13px;
  height: 13px;
  border: 2px solid currentColor;
  border-right-color: transparent;
  border-radius: 50%;
  animation: spin-360 0.8s linear infinite;
}

.step-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--text-muted);
}

.phase-body {
  flex: 1;
  min-width: 0;
}

.phase-top-line {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: 0.5rem;
}

.phase-title {
  font-size: 0.82rem;
  font-weight: 700;
  color: var(--text-primary);
}

.phase-state-label {
  font-size: 0.68rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  flex-shrink: 0;
}

.phase-desc {
  margin: 0.2rem 0 0 0;
  font-size: 0.76rem;
  color: var(--text-secondary);
  line-height: 1.4;
}

.telemetry-log {
  background: var(--bg-code);
  color: var(--text-code);
  border: 1px solid var(--border-subtle);
  border-radius: 0.55rem;
  padding: 0.65rem 0.85rem;
  font-size: 0.76rem;
  display: flex;
  flex-direction: column;
  gap: 0.28rem;
}

.log-heading {
  font-size: 0.68rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  color: #94a3b8;
  margin-bottom: 0.15rem;
}

.log-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  line-height: 1.4;

  .log-time {
    color: #64748b;
  }

  .log-stage {
    color: #60a5fa;
    font-weight: 700;
    min-width: 118px;
  }

  .log-msg {
    color: #e2e8f0;
  }
}

@keyframes spin-360 {
  to {
    transform: rotate(360deg);
  }
}

@keyframes pulse-glow {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.45;
  }
}
</style>

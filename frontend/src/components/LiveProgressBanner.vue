<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { ProgressEvent } from '@/api/types'
import type { PipelineLogEntry } from '@/stores/auditStore'

const props = withDefaults(
  defineProps<{
    progress: ProgressEvent
    logs?: PipelineLogEntry[]
    engineLabel?: string
    fileName?: string
  }>(),
  {
    logs: () => [],
    engineLabel: 'Hybrid AST + AI Pipeline',
    fileName: undefined,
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
    title: 'Preparing the engine',
    description: 'Checking settings and model availability.',
  },
  {
    id: 'parsing',
    matchStages: ['PARSING'],
    minPercent: 18,
    title: 'Reading the code structure',
    description: 'Mapping template, script and styles line by line.',
  },
  {
    id: 'static',
    matchStages: ['STATIC_PRECHECK'],
    minPercent: 32,
    title: 'Running rule checks',
    description: 'Colour contrast, keyboard access and Vue rules.',
  },
  {
    id: 'reasoning',
    matchStages: ['WCAG_AUDIT', 'BEST_PRACTICES', 'ANALYZING'],
    minPercent: 45,
    title: 'Reviewing accessibility and code quality',
    description: 'ARIA semantics, reactivity and TypeScript types.',
  },
  {
    id: 'tests',
    matchStages: ['TEST_GEN'],
    minPercent: 78,
    title: 'Writing unit tests',
    description: 'Building a runnable Vitest / Jest skeleton.',
  },
  {
    id: 'finalize',
    matchStages: ['FINALIZING', 'PERSISTING', 'COMPLETED'],
    minPercent: 93,
    title: 'Scoring and saving the report',
    description: 'Calculating the final scores.',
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

const RING = 2 * Math.PI * 54
</script>

<template>
  <section class="audit-run" role="status" aria-live="polite">
    <div class="run-summary">
      <div
        class="ring"
        role="progressbar"
        aria-label="Audit progress"
        aria-valuemin="0"
        aria-valuemax="100"
        :aria-valuenow="progress.percent"
      >
        <svg viewBox="0 0 120 120" aria-hidden="true">
          <circle cx="60" cy="60" r="54" class="ring-track" />
          <circle
            cx="60"
            cy="60"
            r="54"
            class="ring-fill"
            :stroke-dasharray="RING"
            :stroke-dashoffset="RING * (1 - progress.percent / 100)"
          />
        </svg>
        <strong>{{ progress.percent }}<small>%</small></strong>
      </div>

      <h2>{{ progress.status === 'COMPLETED' ? 'Audit complete' : 'Auditing' }}
        <span v-if="fileName">{{ fileName }}</span>
      </h2>
      <p class="current">{{ progress.message }}</p>
      <p class="meta">{{ engineLabel }} · {{ formattedElapsed }} elapsed</p>
    </div>

    <ol class="steps">
      <li v-for="(phase, idx) in PHASES" :key="phase.id" :class="`is-${phaseState(idx)}`">
        <span class="marker" aria-hidden="true">
          <template v-if="phaseState(idx) === 'done'">✓</template>
          <span v-else-if="phaseState(idx) === 'active'" class="spinner" />
          <template v-else>{{ idx + 1 }}</template>
        </span>
        <span class="step-text">
          <strong>{{ phase.title }}</strong>
          <span>{{ phase.description }}</span>
        </span>
      </li>
    </ol>

    <details v-if="logs.length > 0" class="log">
      <summary>Activity log</summary>
      <div v-for="(entry, i) in logs" :key="i" class="log-row">
        <code>{{ entry.timeLabel }}</code>
        <span>{{ entry.message }}</span>
      </div>
    </details>
  </section>
</template>

<style scoped lang="scss">
.audit-run {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr);
  gap: 2rem;
  align-items: center;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 1rem;
  box-shadow: var(--shadow-card);
  padding: 2rem;
  min-width: 0;
}

.run-summary {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 0.5rem;
  min-width: 0;

  h2 {
    margin: 0.75rem 0 0;
    font-size: 1.25rem;
    overflow-wrap: anywhere;
  }

  p {
    margin: 0;
    overflow-wrap: anywhere;
  }
}

.current {
  color: var(--text-secondary);
  font-size: 0.92rem;
  min-height: 2.8em;
}

.meta {
  color: var(--text-muted);
  font-size: 0.78rem;
}

.ring {
  position: relative;
  width: 11rem;
  height: 11rem;

  svg {
    width: 100%;
    height: 100%;
    transform: rotate(-90deg);
  }

  circle {
    fill: none;
    stroke-width: 8;
  }

  .ring-track {
    stroke: var(--gauge-track);
  }

  .ring-fill {
    stroke: var(--accent-primary);
    stroke-linecap: round;
    transition: stroke-dashoffset 0.45s ease;
  }

  strong {
    position: absolute;
    inset: 0;
    display: grid;
    place-content: center;
    grid-auto-flow: column;
    align-items: baseline;
    font-size: 2.6rem;

    small {
      font-size: 1rem;
      color: var(--text-muted);
    }
  }
}

.steps {
  list-style: none;
  margin: 0;
  padding: 0;
  min-width: 0;

  li {
    position: relative;
    display: flex;
    gap: 0.9rem;
    padding-bottom: 1.1rem;
  }

  // Line joining one step to the next.
  li:not(:last-child)::before {
    content: '';
    position: absolute;
    left: 0.9rem;
    top: 1.9rem;
    bottom: 0.1rem;
    width: 2px;
    background: var(--border-strong);
  }

  li.is-done::before {
    background: var(--status-pass-stroke);
  }

  li:last-child {
    padding-bottom: 0;
  }
}

.marker {
  width: 1.9rem;
  height: 1.9rem;
  flex-shrink: 0;
  display: grid;
  place-items: center;
  border-radius: 50%;
  border: 2px solid var(--border-strong);
  font-size: 0.78rem;
  font-weight: 800;
  color: var(--text-muted);

  .is-done & {
    background: var(--status-pass-bg);
    border-color: var(--status-pass-stroke);
    color: var(--status-pass-text);
  }

  .is-active & {
    border-color: var(--accent-primary);
    background: var(--accent-soft-bg);
  }
}

.spinner {
  width: 0.9rem;
  height: 0.9rem;
  border-radius: 50%;
  border: 2px solid var(--accent-primary);
  border-right-color: transparent;
  animation: spin 0.8s linear infinite;
}

.step-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
  font-size: 0.9rem;

  span {
    font-size: 0.78rem;
    color: var(--text-muted);
  }

  .is-pending & strong {
    color: var(--text-muted);
    font-weight: 500;
  }
}

.log {
  grid-column: 1 / -1;
  border-top: 1px solid var(--border-subtle);
  padding-top: 0.75rem;
  font-size: 0.78rem;

  summary {
    cursor: pointer;
    color: var(--accent-text);
    font-weight: 600;
  }
}

.log-row {
  display: flex;
  gap: 0.75rem;
  padding-top: 0.35rem;
  color: var(--text-secondary);

  span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 780px) {
  .audit-run {
    grid-template-columns: minmax(0, 1fr);
    padding: 1.25rem;
  }
}
</style>

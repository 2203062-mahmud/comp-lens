<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  label: string
  score: number
  subtitle?: string
}>()

const clamped = computed(() => Math.max(0, Math.min(100, Math.round(props.score))))
const radius = 38
const circumference = 2 * Math.PI * radius
const dashOffset = computed(() => circumference - (clamped.value / 100) * circumference)

const tone = computed(() => {
  if (clamped.value >= 85) {
    return {
      stroke: 'var(--status-pass-stroke)',
      text: 'var(--status-pass-text)',
      badge: 'Pass',
    }
  }
  if (clamped.value >= 60) {
    return {
      stroke: 'var(--status-warn-stroke)',
      text: 'var(--status-warn-text)',
      badge: 'Review',
    }
  }
  return {
    stroke: 'var(--status-danger-stroke)',
    text: 'var(--status-danger-text)',
    badge: 'Critical',
  }
})
</script>

<template>
  <div
    class="gauge-card"
    role="meter"
    :aria-label="`${label}: ${clamped} out of 100`"
    :aria-valuenow="clamped"
    aria-valuemin="0"
    aria-valuemax="100"
  >
    <div class="gauge-ring">
      <svg viewBox="0 0 100 100" width="88" height="88" aria-hidden="true">
        <circle cx="50" cy="50" :r="radius" class="track" />
        <circle
          cx="50"
          cy="50"
          :r="radius"
          class="progress"
          :style="{
            stroke: tone.stroke,
            strokeDasharray: `${circumference} ${circumference}`,
            strokeDashoffset: `${dashOffset}`,
          }"
        />
      </svg>
      <div class="gauge-number" :style="{ color: tone.text }">{{ clamped }}</div>
    </div>
    <div class="gauge-meta">
      <div class="gauge-label">{{ label }}</div>
      <span class="gauge-badge" :style="{ color: tone.text }">{{ tone.badge }}</span>
      <p v-if="subtitle" class="gauge-sub">{{ subtitle }}</p>
    </div>
  </div>
</template>

<style scoped lang="scss">
.gauge-card {
  display: flex;
  align-items: center;
  gap: 1rem;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.75rem;
  padding: 1rem 1.2rem;
}

.gauge-ring {
  position: relative;
  width: 88px;
  height: 88px;
  flex-shrink: 0;

  svg {
    transform: rotate(-90deg);
  }

  .track {
    fill: none;
    stroke: var(--gauge-track);
    stroke-width: 8;
  }

  .progress {
    fill: none;
    stroke-width: 8;
    stroke-linecap: round;
    transition: stroke-dashoffset 0.4s ease;
  }
}

.gauge-number {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 1.45rem;
  font-weight: 800;
}

.gauge-meta {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}

.gauge-label {
  font-weight: 700;
  color: var(--text-primary);
  font-size: 0.95rem;
}

.gauge-badge {
  font-size: 0.78rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.gauge-sub {
  margin: 0;
  font-size: 0.8rem;
  color: var(--text-muted);
}
</style>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { EngineAvailabilityStatus, ProviderStatusItem } from '@/api/types'

const props = defineProps<{
  modelValue: string
  items: ProviderStatusItem[]
  loading?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const open = ref(false)
const rootEl = ref<HTMLDivElement | null>(null)

const ephemeralOption: ProviderStatusItem = {
  id: 'ephemeral',
  config_id: null,
  label: 'One-Time Remote API Key (Ephemeral BYOK)',
  provider_type: 'remote_api',
  provider_name: 'custom',
  model_name: 'Verify per-request',
  is_default: false,
  configured: true,
  status: 'active',
  reason: 'Supply a temporary API key for a single audit without saving to database.',
  latency_ms: 0,
}

const allOptions = computed(() => [...props.items, ephemeralOption])

const selectedItem = computed(
  () => allOptions.value.find((it) => it.id === props.modelValue) ?? allOptions.value[0] ?? ephemeralOption,
)

function statusBadgeLabel(st: EngineAvailabilityStatus, id: string): string {
  if (id === 'ephemeral') return 'Manual Key'
  if (st === 'active') return 'Active'
  if (st === 'unconfigured') return 'Unconfigured'
  return 'Inactive'
}

function choose(id: string): void {
  emit('update:modelValue', id)
  open.value = false
}

function handleDocumentClick(e: MouseEvent): void {
  if (!open.value || !rootEl.value) return
  if (!rootEl.value.contains(e.target as Node)) {
    open.value = false
  }
}

function handleKeydown(e: KeyboardEvent): void {
  if (e.key === 'Escape') {
    open.value = false
  }
}

onMounted(() => {
  document.addEventListener('mousedown', handleDocumentClick)
  document.addEventListener('keydown', handleKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', handleDocumentClick)
  document.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <div ref="rootEl" class="engine-selector">
    <button
      type="button"
      class="selector-trigger"
      :class="{
        'is-unusable':
          selectedItem.id !== 'ephemeral' && selectedItem.status !== 'active',
      }"
      aria-haspopup="listbox"
      :aria-expanded="open"
      @click="open = !open"
    >
      <div class="trigger-main">
        <span class="status-dot" :class="`dot-${selectedItem.status}`" aria-hidden="true" />
        <div class="trigger-text">
          <span class="trigger-title">
            {{ selectedItem.label }}
            <span v-if="selectedItem.is_default" class="default-tag">Default</span>
          </span>
          <span class="trigger-sub">{{ selectedItem.model_name }}</span>
        </div>
      </div>

      <div class="trigger-right">
        <span class="status-pill" :class="`pill-${selectedItem.status}`">
          {{ statusBadgeLabel(selectedItem.status, selectedItem.id) }}
        </span>
        <span class="chevron" aria-hidden="true">&#9662;</span>
      </div>
    </button>

    <ul
      v-if="open"
      class="selector-menu"
      role="listbox"
      aria-label="Available analysis engines and LLM providers"
    >
      <li
        v-for="opt in allOptions"
        :key="opt.id"
        role="option"
        :aria-selected="opt.id === modelValue"
        class="menu-option"
        :class="{
          selected: opt.id === modelValue,
          faded: opt.id !== 'ephemeral' && opt.status !== 'active',
        }"
        @click="choose(opt.id)"
      >
        <div class="opt-left">
          <span class="status-dot" :class="`dot-${opt.status}`" aria-hidden="true" />
          <div class="opt-details">
            <div class="opt-title-row">
              <span class="opt-label">{{ opt.label }}</span>
              <span v-if="opt.is_default" class="default-tag">Default</span>
            </div>
            <div class="opt-meta">
              <code>{{ opt.model_name }}</code>
              <span v-if="opt.key_hint"> &bull; {{ opt.key_hint }}</span>
              <span v-if="opt.status === 'active' && opt.latency_ms > 1">
                &bull; {{ opt.latency_ms }} ms
              </span>
            </div>
          </div>
        </div>

        <span class="status-pill" :class="`pill-${opt.status}`">
          {{ statusBadgeLabel(opt.status, opt.id) }}
        </span>
      </li>
    </ul>
  </div>
</template>

<style scoped lang="scss">
.engine-selector {
  position: relative;
  width: 100%;
}

.selector-trigger {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
  padding: 0.55rem 0.7rem;
  background: var(--input-bg);
  border: 1px solid var(--input-border);
  border-radius: 0.45rem;
  color: var(--text-primary);
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s ease;

  &:hover {
    border-color: var(--border-strong);
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 1px;
  }

  &.is-unusable {
    border-color: var(--status-warn-border);
    background: var(--rationale-bg);
  }
}

.trigger-main {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  min-width: 0;
}

.trigger-text {
  display: flex;
  flex-direction: column;
  min-width: 0;

  .trigger-title {
    font-size: 0.84rem;
    font-weight: 700;
    color: var(--text-primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .trigger-sub {
    font-size: 0.74rem;
    color: var(--text-muted);
    font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  }
}

.trigger-right {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  flex-shrink: 0;
}

.chevron {
  font-size: 0.72rem;
  color: var(--text-muted);
}

.selector-menu {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  right: 0;
  z-index: 40;
  list-style: none;
  margin: 0;
  padding: 0.35rem;
  background: var(--bg-surface);
  border: 1px solid var(--border-strong);
  border-radius: 0.55rem;
  box-shadow: var(--shadow-card);
  max-height: 340px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
}

.menu-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
  padding: 0.55rem 0.65rem;
  border-radius: 0.4rem;
  cursor: pointer;
  transition:
    background-color 0.12s ease,
    opacity 0.12s ease;

  &:hover {
    background: var(--bg-subtle);
  }

  &.selected {
    background: var(--accent-soft-bg);
    outline: 1px solid var(--accent-soft-border);
  }

  &.faded {
    opacity: 0.52;

    &:hover {
      opacity: 0.78;
    }

    .opt-label {
      text-decoration: none;
      color: var(--text-secondary);
    }
  }
}

.opt-left {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  min-width: 0;
}

.opt-details {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.opt-title-row {
  display: flex;
  align-items: center;
  gap: 0.35rem;
}

.opt-label {
  font-size: 0.82rem;
  font-weight: 700;
  color: var(--text-primary);
}

.opt-meta {
  font-size: 0.72rem;
  color: var(--text-muted);

  code {
    font-size: 0.72rem;
  }
}

.default-tag {
  background: var(--accent-soft-bg);
  color: var(--accent-text);
  font-size: 0.65rem;
  font-weight: 700;
  padding: 0.05rem 0.38rem;
  border-radius: 999px;
  margin-left: 0.25rem;
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;

  &.dot-active {
    background: var(--status-pass-stroke);
  }
  &.dot-inactive {
    background: var(--status-danger-stroke);
  }
  &.dot-unconfigured {
    background: var(--text-muted);
  }
}

.status-pill {
  font-size: 0.66rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.03em;
  padding: 0.12rem 0.45rem;
  border-radius: 999px;
  flex-shrink: 0;

  &.pill-active {
    background: var(--status-pass-bg);
    color: var(--status-pass-text);
  }
  &.pill-inactive {
    background: var(--status-danger-bg);
    color: var(--status-danger-text);
  }
  &.pill-unconfigured {
    background: var(--bg-subtle);
    color: var(--text-muted);
    border: 1px dashed var(--border-strong);
  }
}
</style>

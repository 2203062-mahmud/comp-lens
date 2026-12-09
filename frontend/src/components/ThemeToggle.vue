<script setup lang="ts">
import { useThemeStore, type ThemePreference } from '@/stores/themeStore'

const themeStore = useThemeStore()

const options: Array<{ value: ThemePreference; label: string; title: string }> = [
  { value: 'light', label: 'Light', title: 'Light mode' },
  { value: 'dark', label: 'Dark', title: 'Dark mode' },
  { value: 'system', label: 'System', title: 'Follow system theme' },
]
</script>

<template>
  <div class="theme-switcher" role="group" aria-label="Color theme preference">
    <button
      v-for="opt in options"
      :key="opt.value"
      type="button"
      class="theme-btn"
      :class="{ active: themeStore.preference === opt.value }"
      :aria-pressed="themeStore.preference === opt.value"
      :title="opt.title"
      @click="themeStore.setPreference(opt.value)"
    >
      <!-- Sun icon -->
      <svg
        v-if="opt.value === 'light'"
        viewBox="0 0 20 20"
        width="14"
        height="14"
        fill="none"
        stroke="currentColor"
        stroke-width="1.8"
        aria-hidden="true"
      >
        <circle cx="10" cy="10" r="3.6" />
        <path
          stroke-linecap="round"
          d="M10 2.2v1.8M10 16v1.8M2.2 10H4M16 10h1.8M4.48 4.48l1.27 1.27M14.25 14.25l1.27 1.27M15.52 4.48l-1.27 1.27M5.75 14.25l-1.27 1.27"
        />
      </svg>

      <!-- Moon icon -->
      <svg
        v-else-if="opt.value === 'dark'"
        viewBox="0 0 20 20"
        width="14"
        height="14"
        fill="none"
        stroke="currentColor"
        stroke-width="1.8"
        aria-hidden="true"
      >
        <path
          stroke-linecap="round"
          stroke-linejoin="round"
          d="M15.8 12.6A6.5 6.5 0 0 1 7.4 4.2a6.5 6.5 0 1 0 8.4 8.4Z"
        />
      </svg>

      <!-- System monitor icon -->
      <svg
        v-else
        viewBox="0 0 20 20"
        width="14"
        height="14"
        fill="none"
        stroke="currentColor"
        stroke-width="1.8"
        aria-hidden="true"
      >
        <rect x="2.5" y="3.5" width="15" height="10" rx="1.5" />
        <path stroke-linecap="round" d="M7 16.5h6M10 13.5v3" />
      </svg>

      <span class="btn-label">{{ opt.label }}</span>
    </button>
  </div>
</template>

<style scoped lang="scss">
.theme-switcher {
  display: inline-flex;
  align-items: center;
  gap: 0.15rem;
  background: var(--bg-subtle);
  border: 1px solid var(--border-strong);
  border-radius: 0.5rem;
  padding: 0.2rem;
}

.theme-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  border: none;
  background: transparent;
  color: var(--text-secondary);
  font-size: 0.76rem;
  font-weight: 600;
  padding: 0.28rem 0.55rem;
  border-radius: 0.35rem;
  cursor: pointer;
  transition:
    background-color 0.15s ease,
    color 0.15s ease;

  &:hover {
    color: var(--text-primary);
  }

  &.active {
    background: var(--bg-surface);
    color: var(--accent-text);
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.12);
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }

  @media (max-width: 700px) {
    .btn-label {
      display: none;
    }
  }
}
</style>

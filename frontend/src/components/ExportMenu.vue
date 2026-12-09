<script setup lang="ts">
const props = defineProps<{
  exportingFormat: 'html' | 'pdf' | null
}>()

const emit = defineEmits<{
  export: [format: 'html' | 'pdf']
}>()
</script>

<template>
  <div class="export-actions" role="group" aria-label="Export compliance report">
    <button
      type="button"
      class="export-btn html-btn"
      :disabled="props.exportingFormat !== null"
      @click="emit('export', 'html')"
    >
      {{ props.exportingFormat === 'html' ? 'Generating HTML...' : 'Export HTML' }}
    </button>
    <button
      type="button"
      class="export-btn pdf-btn"
      :disabled="props.exportingFormat !== null"
      @click="emit('export', 'pdf')"
    >
      {{ props.exportingFormat === 'pdf' ? 'Rendering PDF...' : 'Export PDF' }}
    </button>
  </div>
</template>

<style scoped lang="scss">
.export-actions {
  display: flex;
  gap: 0.6rem;
  flex-wrap: wrap;
}

.export-btn {
  padding: 0.5rem 0.95rem;
  border-radius: 0.45rem;
  font-weight: 600;
  font-size: 0.86rem;
  cursor: pointer;
  transition: background 0.15s ease;

  &:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }
}

.html-btn {
  background: var(--bg-surface);
  border: 1px solid var(--border-strong);
  color: var(--text-primary);

  &:hover:not(:disabled) {
    background: var(--bg-subtle);
  }
}

.pdf-btn {
  background: var(--accent-primary);
  border: 1px solid var(--accent-primary);
  color: var(--accent-on-primary);

  &:hover:not(:disabled) {
    background: var(--accent-primary-hover);
  }
}
</style>

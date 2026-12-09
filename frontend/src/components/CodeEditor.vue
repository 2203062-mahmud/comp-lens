<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Compartment, EditorState, type Extension } from '@codemirror/state'
import { EditorView, keymap, lineNumbers, highlightActiveLine } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { defaultHighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { vue } from '@codemirror/lang-vue'
import { javascript } from '@codemirror/lang-javascript'
import { css } from '@codemirror/lang-css'
import { oneDark } from '@codemirror/theme-one-dark'
import { useThemeStore, type ResolvedTheme } from '@/stores/themeStore'
import type { FileType } from '@/api/types'

const props = withDefaults(
  defineProps<{
    modelValue: string
    fileType?: FileType
    readOnly?: boolean
    ariaLabel?: string
  }>(),
  {
    fileType: 'vue_sfc',
    readOnly: false,
    ariaLabel: 'Component source code editor',
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const themeStore = useThemeStore()
const editorRoot = ref<HTMLDivElement | null>(null)
let view: EditorView | null = null
const langCompartment = new Compartment()
const readOnlyCompartment = new Compartment()
const themeCompartment = new Compartment()

const lightEditorTheme = EditorView.theme(
  {
    '&': {
      backgroundColor: '#f8fafc',
      color: '#0f172a',
    },
    '.cm-content': {
      caretColor: '#1d4ed8',
    },
    '.cm-gutters': {
      backgroundColor: '#f1f5f9',
      color: '#64748b',
      borderRight: '1px solid #e2e8f0',
    },
    '.cm-activeLineGutter': {
      backgroundColor: '#e2e8f0',
      color: '#0f172a',
    },
    '.cm-activeLine': {
      backgroundColor: 'rgba(37, 99, 235, 0.06)',
    },
  },
  { dark: false },
)

function getLanguageExtension(ft: FileType): Extension {
  if (ft === 'typescript') return javascript({ typescript: true })
  if (ft === 'scss') return css()
  return vue()
}

function getThemeExtension(mode: ResolvedTheme): Extension {
  if (mode === 'dark') {
    return oneDark
  }
  return [lightEditorTheme, syntaxHighlighting(defaultHighlightStyle, { fallback: true })]
}

onMounted(() => {
  if (!editorRoot.value) return

  const state = EditorState.create({
    doc: props.modelValue,
    extensions: [
      lineNumbers(),
      highlightActiveLine(),
      history(),
      keymap.of([...defaultKeymap, ...historyKeymap]),
      themeCompartment.of(getThemeExtension(themeStore.resolvedTheme)),
      langCompartment.of(getLanguageExtension(props.fileType)),
      readOnlyCompartment.of(EditorState.readOnly.of(props.readOnly)),
      EditorView.contentAttributes.of({ 'aria-label': props.ariaLabel }),
      EditorView.updateListener.of((update) => {
        if (update.docChanged) {
          const next = update.state.doc.toString()
          if (next !== props.modelValue) {
            emit('update:modelValue', next)
          }
        }
      }),
    ],
  })

  view = new EditorView({
    state,
    parent: editorRoot.value,
  })
})

watch(
  () => props.modelValue,
  (newVal) => {
    if (!view) return
    const current = view.state.doc.toString()
    if (newVal !== current) {
      view.dispatch({
        changes: { from: 0, to: current.length, insert: newVal },
      })
    }
  },
)

watch(
  () => props.fileType,
  (newType) => {
    if (!view) return
    view.dispatch({
      effects: langCompartment.reconfigure(getLanguageExtension(newType)),
    })
  },
)

watch(
  () => props.readOnly,
  (ro) => {
    if (!view) return
    view.dispatch({
      effects: readOnlyCompartment.reconfigure(EditorState.readOnly.of(ro)),
    })
  },
)

watch(
  () => themeStore.resolvedTheme,
  (mode) => {
    if (!view) return
    view.dispatch({
      effects: themeCompartment.reconfigure(getThemeExtension(mode)),
    })
  },
)

onBeforeUnmount(() => {
  view?.destroy()
  view = null
})
</script>

<template>
  <div ref="editorRoot" class="cm-wrapper" :data-editor-theme="themeStore.resolvedTheme" />
</template>

<style scoped lang="scss">
.cm-wrapper {
  border: 1px solid var(--border-strong);
  border-radius: 0.6rem;
  overflow: hidden;
  background: var(--bg-muted);
  min-height: 360px;

  :deep(.cm-editor) {
    height: 390px;
    font-size: 0.88rem;
  }

  :deep(.cm-scroller) {
    font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
    line-height: 1.5;
  }
}
</style>

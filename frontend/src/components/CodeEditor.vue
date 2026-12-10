<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Compartment, EditorState, type Extension } from '@codemirror/state'
import {
  Decoration,
  EditorView,
  highlightActiveLine,
  keymap,
  lineNumbers,
  placeholder as placeholderText,
} from '@codemirror/view'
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
    placeholder?: string
    errorLines?: number[]
  }>(),
  {
    fileType: 'vue_sfc',
    readOnly: false,
    ariaLabel: 'Component source code editor',
    placeholder: '',
    errorLines: () => [],
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  paste: []
}>()

const themeStore = useThemeStore()
const editorRoot = ref<HTMLDivElement | null>(null)
let view: EditorView | null = null
const langCompartment = new Compartment()
const readOnlyCompartment = new Compartment()
const themeCompartment = new Compartment()
const errorCompartment = new Compartment()

function errorExtension(lines: number[]): Extension {
  return EditorView.decorations.of((editor) => {
    const marks = [...new Set(lines)]
      .filter((n) => n >= 1 && n <= editor.state.doc.lines)
      .sort((a, b) => a - b)
      .map((n) => Decoration.line({ class: 'cm-error-line' }).range(editor.state.doc.line(n).from))
    return Decoration.set(marks)
  })
}

function focusLine(line: number): void {
  if (!view || line < 1 || line > view.state.doc.lines) return
  const { from } = view.state.doc.line(line)
  view.dispatch({ selection: { anchor: from }, effects: EditorView.scrollIntoView(from, { y: 'center' }) })
  view.focus()
}

defineExpose({ focusLine })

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
      placeholderText(props.placeholder),
      errorCompartment.of(errorExtension(props.errorLines)),
      EditorView.domEventHandlers({
        paste: () => {
          emit('paste')
          return false
        },
      }),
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
  () => props.errorLines,
  (lines) => view?.dispatch({ effects: errorCompartment.reconfigure(errorExtension(lines)) }),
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
    height: var(--editor-height, 390px);
    font-size: 0.88rem;
  }

  :deep(.cm-error-line) {
    background: var(--status-danger-bg);
    box-shadow: inset 3px 0 0 var(--status-danger-stroke);
  }

  :deep(.cm-scroller) {
    font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
    line-height: 1.5;
  }
}
</style>

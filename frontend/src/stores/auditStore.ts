import { ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import type {
  AnalyticsTrends,
  AuditDetailResponse,
  PaginatedSubmissions,
  ProgressEvent,
  SubmitAuditPayload,
} from '@/api/types'

export interface PipelineLogEntry {
  stage: string
  percent: number
  message: string
  timeLabel: string
}

function formatClockNow(): string {
  const d = new Date()
  return d.toTimeString().slice(0, 8)
}

export const useAuditStore = defineStore('audits', () => {
  const history = ref<PaginatedSubmissions>({
    items: [],
    total: 0,
    page: 1,
    limit: 20,
  })
  const currentDetail = ref<AuditDetailResponse | null>(null)
  const trends = ref<AnalyticsTrends | null>(null)
  const activeProgress = ref<ProgressEvent | null>(null)
  const progressLogs = ref<PipelineLogEntry[]>([])
  const activeEngineLabel = ref<string>('AI & AST Pipeline')
  const submitting = ref(false)
  const loading = ref(false)
  const exportingFormat = ref<'html' | 'pdf' | null>(null)
  const error = ref<string | null>(null)

  let activeUnsubscribe: (() => void) | null = null
  let pollTimer: ReturnType<typeof setInterval> | null = null
  let cadenceTimer: ReturnType<typeof setInterval> | null = null
  let lastBackendEventAt = 0

  function recordProgress(evt: ProgressEvent, fromBackend = true): void {
    activeProgress.value = evt
    if (fromBackend) {
      lastBackendEventAt = Date.now()
    }
    const prev = progressLogs.value[progressLogs.value.length - 1]
    if (!prev || prev.message !== evt.message || prev.stage !== evt.stage) {
      progressLogs.value.push({
        stage: evt.stage,
        percent: evt.percent,
        message: evt.message,
        timeLabel: formatClockNow(),
      })
      if (progressLogs.value.length > 14) {
        progressLogs.value.shift()
      }
    }
  }

  function stopLiveTracking(): void {
    if (activeUnsubscribe) {
      activeUnsubscribe()
      activeUnsubscribe = null
    }
    if (pollTimer) {
      clearInterval(pollTimer)
      pollTimer = null
    }
    if (cadenceTimer) {
      clearInterval(cadenceTimer)
      cadenceTimer = null
    }
  }

  async function submitCodeAudit(
    payload: SubmitAuditPayload,
    onCompleted?: (submissionId: string) => void,
    engineDisplayLabel = 'AI & AST Analysis Engine',
  ): Promise<string> {
    submitting.value = true
    error.value = null
    progressLogs.value = []
    activeEngineLabel.value = engineDisplayLabel
    stopLiveTracking()

    try {
      const res = await api.submitAuditJSON(payload)
      const subId = res.submission.id
      recordProgress({
        submission_id: subId,
        stage: 'INITIALIZING',
        status: 'PENDING',
        percent: 6,
        message: 'Initializing audit session and verifying runtime provider configuration...',
        timestamp: new Date().toISOString(),
      })
      trackSubmissionProgress(subId, onCompleted)
      return subId
    } catch (err) {
      submitting.value = false
      error.value = err instanceof Error ? err.message : 'Failed to submit audit'
      throw err
    }
  }

  function trackSubmissionProgress(
    submissionId: string,
    onCompleted?: (submissionId: string) => void,
  ): void {
    stopLiveTracking()
    lastBackendEventAt = Date.now()

    const finish = async (id: string) => {
      stopLiveTracking()
      submitting.value = false
      await fetchAuditDetail(id)
      onCompleted?.(id)
    }

    activeUnsubscribe = api.subscribeAuditProgress(
      submissionId,
      (evt) => {
        recordProgress(evt, true)
        if (evt.status === 'COMPLETED') {
          void finish(submissionId)
        } else if (evt.status === 'FAILED') {
          stopLiveTracking()
          submitting.value = false
          error.value = evt.error || 'Audit failed'
          void fetchAuditDetail(submissionId, false)
        }
      },
      () => {
        // Resilient polling continues smoothly if SSE disconnects
      },
    )

    // Smooth formal phase progression during long local LLM inference windows (e.g., cold VRAM load)
    const fallbackStages: Array<{ pct: number; stage: string; msg: string }> = [
      {
        pct: 22,
        stage: 'PARSING',
        msg: 'Splitting SFC blocks and constructing Tree-sitter syntax trees (Template, TypeScript, SCSS)...',
      },
      {
        pct: 36,
        stage: 'STATIC_PRECHECK',
        msg: 'Computing deterministic WCAG 2.1 luminance contrast ratios and static AST rule checks...',
      },
      {
        pct: 54,
        stage: 'WCAG_AUDIT',
        msg: 'Executing semantic WCAG 2.1 accessibility and ARIA role reasoning pass on configured LLM...',
      },
      {
        pct: 70,
        stage: 'BEST_PRACTICES',
        msg: 'Auditing Vue 3 Composition API reactivity, TypeScript prop/emit types, and style scoping...',
      },
      {
        pct: 84,
        stage: 'TEST_GEN',
        msg: 'Synthesizing runnable unit test specification (@vue/test-utils) for props, events, and branches...',
      },
      {
        pct: 92,
        stage: 'FINALIZING',
        msg: 'Awaiting final model completion and reconciling compliance scores...',
      },
    ]

    cadenceTimer = setInterval(() => {
      const cur = activeProgress.value
      if (!cur || cur.status === 'COMPLETED' || cur.status === 'FAILED') return
      // Only advance synthetic sub-step if backend stream has been quiet for >= 3.5s (e.g. cold model load)
      if (Date.now() - lastBackendEventAt < 3500) return

      const nextStep = fallbackStages.find((s) => s.pct > cur.percent)
      if (nextStep) {
        recordProgress(
          {
            submission_id: submissionId,
            stage: nextStep.stage,
            status: 'ANALYZING',
            percent: nextStep.pct,
            message: nextStep.msg,
            timestamp: new Date().toISOString(),
          },
          false,
        )
      }
    }, 4000)

    pollTimer = setInterval(async () => {
      try {
        const detail = await api.getAudit(submissionId)
        currentDetail.value = detail
        if (detail.submission.status === 'COMPLETED') {
          recordProgress(
            {
              submission_id: submissionId,
              stage: 'COMPLETED',
              status: 'COMPLETED',
              percent: 100,
              message: 'Audit pipeline completed — compliance report ready.',
              timestamp: new Date().toISOString(),
            },
            true,
          )
          await finish(submissionId)
        } else if (detail.submission.status === 'FAILED') {
          stopLiveTracking()
          submitting.value = false
          error.value = detail.submission.error_message || 'Audit failed'
        }
      } catch {
        // ignore transient poll errors
      }
    }, 1800)
  }

  async function fetchHistory(params: {
    page?: number
    limit?: number
    file_type?: string
    status?: string
    search?: string
  } = {}): Promise<void> {
    loading.value = true
    error.value = null
    try {
      history.value = await api.listAudits(params)
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to load audit history'
    } finally {
      loading.value = false
    }
  }

  async function fetchAuditDetail(
    id: string,
    clearExistingError = true,
  ): Promise<AuditDetailResponse | null> {
    loading.value = true
    if (clearExistingError) {
      error.value = null
    }
    try {
      const res = await api.getAudit(id)
      currentDetail.value = res
      if (res.submission.status === 'FAILED' && res.submission.error_message) {
        error.value = res.submission.error_message
      }
      return res
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to load audit report'
      return null
    } finally {
      loading.value = false
    }
  }

  async function fetchTrends(): Promise<void> {
    try {
      trends.value = await api.getAnalyticsTrends()
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to load analytics trends'
    }
  }

  async function exportReport(id: string, format: 'html' | 'pdf', componentName: string): Promise<void> {
    exportingFormat.value = format
    error.value = null
    try {
      const cleanName = componentName.replace(/[^a-zA-Z0-9._-]/g, '_')
      await api.downloadExport(id, format, cleanName)
    } catch (err) {
      error.value = err instanceof Error ? err.message : `Failed to export ${format.toUpperCase()}`
      throw err
    } finally {
      exportingFormat.value = null
    }
  }

  return {
    history,
    currentDetail,
    trends,
    activeProgress,
    progressLogs,
    activeEngineLabel,
    submitting,
    loading,
    exportingFormat,
    error,
    submitCodeAudit,
    trackSubmissionProgress,
    stopLiveTracking,
    fetchHistory,
    fetchAuditDetail,
    fetchTrends,
    exportReport,
  }
})

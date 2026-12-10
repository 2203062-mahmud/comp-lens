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
  let reconcileTimer: ReturnType<typeof setInterval> | null = null
  let lastBackendEventAt = 0

  function recordProgress(evt: ProgressEvent): void {
    activeProgress.value = evt
    lastBackendEventAt = Date.now()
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
    if (reconcileTimer) {
      clearInterval(reconcileTimer)
      reconcileTimer = null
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

  // Progress is driven only by the server's event stream. The stream reconnects by itself
  // and the server replays the latest event, so the UI never guesses a stage. A slow
  // reconciliation check only acts when the stream has been silent for a long time and
  // the server reports a final state.
  const RECONCILE_AFTER_SILENCE_MS = 15000
  const FINAL_STATE_HOLD_MS = 900

  function trackSubmissionProgress(
    submissionId: string,
    onCompleted?: (submissionId: string) => void,
  ): void {
    stopLiveTracking()
    lastBackendEventAt = Date.now()
    let finished = false

    const finish = async (id: string) => {
      if (finished) return
      finished = true
      stopLiveTracking()
      // Keep the completed state on screen briefly so the final step is visible.
      await new Promise((resolve) => setTimeout(resolve, FINAL_STATE_HOLD_MS))
      await fetchAuditDetail(id)
      submitting.value = false
      onCompleted?.(id)
    }

    const fail = (message: string) => {
      stopLiveTracking()
      submitting.value = false
      error.value = message
      void fetchAuditDetail(submissionId, false)
    }

    activeUnsubscribe = api.subscribeAuditProgress(
      submissionId,
      (evt) => {
        recordProgress(evt)
        if (evt.status === 'COMPLETED') {
          void finish(submissionId)
        } else if (evt.status === 'FAILED') {
          fail(evt.error || 'Audit failed')
        }
      },
      () => {
        // Network drops are handled by the stream's automatic reconnect.
      },
    )

    reconcileTimer = setInterval(async () => {
      if (Date.now() - lastBackendEventAt < RECONCILE_AFTER_SILENCE_MS) return
      try {
        const detail = await api.getAudit(submissionId)
        currentDetail.value = detail
        if (detail.submission.status === 'COMPLETED') {
          await finish(submissionId)
        } else if (detail.submission.status === 'FAILED') {
          fail(detail.submission.error_message || 'Audit failed')
        }
      } catch {
        // Transient errors are retried on the next tick.
      }
    }, 10000)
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

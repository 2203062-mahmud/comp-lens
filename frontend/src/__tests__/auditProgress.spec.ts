import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { api } from '@/api/client'
import { useAuditStore } from '@/stores/auditStore'
import type { ProgressEvent } from '@/api/types'

const evt = (stage: string, percent: number, status: ProgressEvent['status'] = 'ANALYZING'): ProgressEvent => ({
  submission_id: 's1',
  stage,
  status,
  percent,
  message: `${stage} message`,
  timestamp: new Date().toISOString(),
})

describe('audit progress is driven only by the server', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    setActivePinia(createPinia())
  })

  it('does not invent stages while the server is silent', () => {
    let emit: (e: ProgressEvent) => void = () => {}
    vi.spyOn(api, 'subscribeAuditProgress').mockImplementation((_id, onEvent) => {
      emit = onEvent
      return () => {}
    })
    vi.spyOn(api, 'getAudit').mockResolvedValue({
      submission: { status: 'ANALYZING' } as never,
      report: null,
      issues: [],
    })

    const store = useAuditStore()
    store.trackSubmissionProgress('s1')
    emit(evt('PARSING', 25))

    vi.advanceTimersByTime(60000)
    expect(store.activeProgress?.stage).toBe('PARSING')
    expect(store.activeProgress?.percent).toBe(25)
  })

  it('shows the save step and holds completion before navigating', async () => {
    let emit: (e: ProgressEvent) => void = () => {}
    vi.spyOn(api, 'subscribeAuditProgress').mockImplementation((_id, onEvent) => {
      emit = onEvent
      return () => {}
    })
    vi.spyOn(api, 'getAudit').mockResolvedValue({
      submission: { status: 'COMPLETED' } as never,
      report: null,
      issues: [],
    })
    const onCompleted = vi.fn()

    const store = useAuditStore()
    store.trackSubmissionProgress('s1', onCompleted)
    emit(evt('PERSISTING', 98))
    expect(store.activeProgress?.stage).toBe('PERSISTING')

    emit(evt('COMPLETED', 100, 'COMPLETED'))
    expect(store.activeProgress?.status).toBe('COMPLETED')
    expect(onCompleted).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(1000)
    expect(onCompleted).toHaveBeenCalledWith('s1')
  })
})

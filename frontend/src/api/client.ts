import type {
  AnalyticsTrends,
  AuditDetailResponse,
  AuthResponse,
  LLMConfig,
  LLMTestResult,
  PaginatedSubmissions,
  ProgressEvent,
  ProviderStatusItem,
  ProviderType,
  RuleProfile,
  SourceCheckResult,
  Submission,
  SubmitAuditPayload,
  TestFramework,
  User,
  WCAGLevel,
} from './types'

export const API_BASE_URL =
  import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8080/api/v1'

const ACCESS_TOKEN_KEY = 'complens_access_token'
const REFRESH_TOKEN_KEY = 'complens_refresh_token'

function getBrowserStorage(): Storage | null {
  try {
    if (typeof window !== 'undefined' && window.localStorage && typeof window.localStorage.getItem === 'function') {
      return window.localStorage
    }
  } catch {
    // Ignore
  }
  return null
}

export function getStoredAccessToken(): string | null {
  try {
    return getBrowserStorage()?.getItem(ACCESS_TOKEN_KEY) ?? null
  } catch {
    return null
  }
}

export function setStoredTokens(access: string, refresh: string): void {
  try {
    const st = getBrowserStorage()
    st?.setItem(ACCESS_TOKEN_KEY, access)
    st?.setItem(REFRESH_TOKEN_KEY, refresh)
  } catch {
    // Ignore storage quota / SSR test env warnings
  }
}

export function clearStoredTokens(): void {
  try {
    const st = getBrowserStorage()
    st?.removeItem(ACCESS_TOKEN_KEY)
    st?.removeItem(REFRESH_TOKEN_KEY)
  } catch {
    // Ignore
  }
}

export class ApiError extends Error {
  status: number
  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function requestJSON<T>(
  path: string,
  options: RequestInit = {},
  authenticated = true,
): Promise<T> {
  const headers = new Headers(options.headers || {})
  if (!(options.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  if (authenticated) {
    const token = getStoredAccessToken()
    if (token) {
      headers.set('Authorization', `Bearer ${token}`)
    }
  }

  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...options,
    headers,
  })

  if (!response.ok) {
    let errMsg = `Request failed (${response.status})`
    try {
      const errBody = await response.json()
      if (errBody?.error) {
        errMsg = errBody.error
      } else if (errBody?.detail) {
        errMsg = String(errBody.detail)
      }
    } catch {
      // keep fallback message
    }
    throw new ApiError(errMsg, response.status)
  }

  return response.json() as Promise<T>
}

export const api = {
  healthCheck: () =>
    requestJSON<{ status: string; service: string }>('/health', { method: 'GET' }, false),

  register: (full_name: string, email: string, password: string) =>
    requestJSON<AuthResponse>(
      '/auth/register',
      {
        method: 'POST',
        body: JSON.stringify({ full_name, email, password }),
      },
      false,
    ),

  login: (email: string, password: string) =>
    requestJSON<AuthResponse>(
      '/auth/login',
      {
        method: 'POST',
        body: JSON.stringify({ email, password }),
      },
      false,
    ),

  me: () => requestJSON<{ user: User }>('/auth/me'),

  listLLMConfigs: () => requestJSON<{ items: LLMConfig[] }>('/settings/llm'),

  checkAllLLMStatuses: () =>
    requestJSON<{ items: ProviderStatusItem[] }>('/settings/llm/status'),

  createLLMConfig: (payload: {
    label: string
    provider_type: ProviderType
    provider_name: string
    base_url: string
    model_name: string
    api_key?: string
    is_default?: boolean
  }) =>
    requestJSON<{ config: LLMConfig }>('/settings/llm', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  setDefaultLLMConfig: (id: string) =>
    requestJSON<{ status: string }>(`/settings/llm/${id}/default`, {
      method: 'PUT',
    }),

  deleteLLMConfig: (id: string) =>
    requestJSON<{ status: string }>(`/settings/llm/${id}`, {
      method: 'DELETE',
    }),

  testLLMConnection: (payload: {
    config_id?: string
    provider_type?: ProviderType
    provider_name?: string
    base_url?: string
    model_name?: string
    api_key?: string
  }) =>
    requestJSON<LLMTestResult>('/settings/llm/test', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  listRules: () => requestJSON<{ items: RuleProfile[] }>('/rules'),

  createRule: (payload: {
    name: string
    description: string
    wcag_level: WCAGLevel
    test_runner: TestFramework
    rules_json: Record<string, boolean>
  }) =>
    requestJSON<{ rule_profile: RuleProfile }>('/rules', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  deleteRule: (id: string) =>
    requestJSON<{ status: string }>(`/rules/${id}`, {
      method: 'DELETE',
    }),

  checkSource: (filename: string, source_code: string) =>
    requestJSON<SourceCheckResult>('/audits/check', {
      method: 'POST',
      body: JSON.stringify({ filename, source_code }),
    }),

  submitAuditJSON: (payload: SubmitAuditPayload) =>
    requestJSON<{ submission: Submission }>('/audits', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  submitAuditFile: (
    file: File,
    opts: { rule_profile_id?: string; llm_config_id?: string } = {},
  ) => {
    const form = new FormData()
    form.append('file', file)
    if (opts.rule_profile_id) form.append('rule_profile_id', opts.rule_profile_id)
    if (opts.llm_config_id) form.append('llm_config_id', opts.llm_config_id)
    return requestJSON<{ submission: Submission }>('/audits', {
      method: 'POST',
      body: form,
    })
  },

  listAudits: (params: {
    page?: number
    limit?: number
    file_type?: string
    status?: string
    search?: string
  } = {}) => {
    const qs = new URLSearchParams()
    if (params.page) qs.set('page', String(params.page))
    if (params.limit) qs.set('limit', String(params.limit))
    if (params.file_type) qs.set('file_type', params.file_type)
    if (params.status) qs.set('status', params.status)
    if (params.search) qs.set('search', params.search)
    const suffix = qs.toString() ? `?${qs.toString()}` : ''
    return requestJSON<PaginatedSubmissions>(`/audits${suffix}`)
  },

  getAudit: (id: string) => requestJSON<AuditDetailResponse>(`/audits/${id}`),

  getAnalyticsTrends: () => requestJSON<AnalyticsTrends>('/analytics/trends'),

  downloadExport: async (id: string, format: 'html' | 'pdf', fallbackName: string) => {
    const token = getStoredAccessToken()
    const headers = new Headers()
    if (token) headers.set('Authorization', `Bearer ${token}`)

    const resp = await fetch(`${API_BASE_URL}/audits/${id}/export?format=${format}`, {
      method: 'GET',
      headers,
    })
    if (!resp.ok) {
      let msg = `Export failed (${resp.status})`
      try {
        const errBody = await resp.json()
        if (errBody?.error) msg = errBody.error
      } catch {
        // ignore
      }
      throw new ApiError(msg, resp.status)
    }

    const blob = await resp.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `${fallbackName}-audit-report.${format}`
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  },

  subscribeAuditProgress: (
    submissionId: string,
    onEvent: (evt: ProgressEvent) => void,
    onError?: (err: unknown) => void,
  ): (() => void) => {
    const token = getStoredAccessToken()
    if (typeof EventSource === 'undefined' || !token) {
      return () => {}
    }

    const streamUrl = `${API_BASE_URL}/audits/${submissionId}/stream?token=${encodeURIComponent(token)}`
    const es = new EventSource(streamUrl)

    const handleProgress = (e: MessageEvent) => {
      try {
        const parsed = JSON.parse(e.data) as ProgressEvent
        onEvent(parsed)
        if (parsed.status === 'COMPLETED' || parsed.status === 'FAILED') {
          es.close()
        }
      } catch (err) {
        onError?.(err)
      }
    }

    es.addEventListener('progress', handleProgress)
    // Keep the stream open on transient errors: EventSource reconnects by itself and the
    // server replays the latest event, so progress stays in sync with the server.
    es.onerror = (err) => {
      onError?.(err)
    }

    return () => {
      es.close()
    }
  },
}

export type FileType = 'vue_sfc' | 'typescript' | 'scss'
export type SeverityLevel = 'critical' | 'high' | 'medium' | 'low' | 'info'
export type IssueCategory = 'accessibility' | 'best_practice' | 'style' | 'compilation_error'
export type WCAGLevel = 'A' | 'AA' | 'AAA'
export type TestFramework = 'vitest' | 'jest'
export type ProviderType = 'remote_api' | 'local_ollama' | 'offline_ast'
export type EngineAvailabilityStatus = 'active' | 'inactive' | 'unconfigured'
export type SubmissionStatus = 'PENDING' | 'PARSING' | 'ANALYZING' | 'COMPLETED' | 'FAILED'

export interface User {
  id: string
  full_name: string
  email: string
  created_at: string
  updated_at: string
}

export interface AuthResponse {
  user: User
  access_token: string
  refresh_token: string
}

export interface LLMConfig {
  id: string
  user_id: string
  label: string
  provider_type: ProviderType
  provider_name: string
  base_url: string
  model_name: string
  key_hint: string | null
  is_default: boolean
  created_at: string
}

export interface LLMTestResult {
  ok: boolean
  model_available?: boolean
  status?: 'active' | 'inactive'
  provider_type: ProviderType
  message: string
  latency_ms: number
  models: string[]
}

export interface ProviderStatusItem {
  id: string
  config_id: string | null
  label: string
  provider_type: ProviderType
  provider_name: string
  model_name: string
  key_hint?: string | null
  is_default: boolean
  configured: boolean
  status: EngineAvailabilityStatus
  reason: string
  latency_ms: number
  available_models?: string[]
}

export interface RuleProfile {
  id: string
  user_id: string | null
  name: string
  description: string
  wcag_level: WCAGLevel
  test_runner: TestFramework
  rules_json: Record<string, boolean | { enabled?: boolean; severity?: SeverityLevel }>
  is_builtin: boolean
  created_at: string
}

export interface Submission {
  id: string
  user_id: string
  rule_profile_id: string | null
  component_name: string
  file_type: FileType
  source_code: string
  source_hash: string
  status: SubmissionStatus
  error_message?: string | null
  created_at: string
}

export interface SubmissionSummary {
  id: string
  component_name: string
  file_type: FileType
  source_hash: string
  status: SubmissionStatus
  error_message?: string | null
  overall_score: number | null
  accessibility_score: number | null
  best_practice_score: number | null
  llm_provider_used: string | null
  llm_model_used: string | null
  issues_count: number
  created_at: string
}

export interface PaginatedSubmissions {
  items: SubmissionSummary[]
  total: number
  page: number
  limit: number
}

export interface AuditReport {
  id: string
  submission_id: string
  llm_provider_used: string
  llm_model_used: string
  accessibility_score: number
  best_practice_score: number
  overall_score: number
  summary_markdown: string
  ast_ir_json: Record<string, unknown>
  generated_test_code: string
  test_framework: TestFramework
  processing_time_ms: number
  created_at: string
}

export interface AuditIssue {
  id: string
  report_id: string
  category: IssueCategory
  severity: SeverityLevel
  rule_code: string
  title: string
  line_start: number | null
  line_end: number | null
  code_snippet: string | null
  suggested_fix: string | null
  rationale: string
  wcag_criterion: string | null
}

export interface AuditDetailResponse {
  submission: Submission
  report: AuditReport | null
  issues: AuditIssue[]
}

export interface ProgressEvent {
  submission_id: string
  stage: string
  status: SubmissionStatus
  percent: number
  message: string
  error?: string
  timestamp: string
}

export interface ScorePoint {
  submission_id: string
  component_name: string
  overall_score: number
  accessibility_score: number
  best_practice_score: number
  created_at: string
}

export interface RecurringIssueStat {
  rule_code: string
  title: string
  category: IssueCategory
  severity: SeverityLevel
  count: number
}

export interface AnalyticsTrends {
  total_audits: number
  completed_audits: number
  avg_overall_score: number
  avg_accessibility_score: number
  avg_best_practice_score: number
  score_timeline: ScorePoint[]
  top_issues: RecurringIssueStat[]
  severity_breakdown: Record<string, number>
  model_agreement: ModelAgreementStat[]
}

export interface ModelAgreementStat {
  provider: string
  model: string
  audits: number
  tree_rule_types: number
  confirmed_rule_types: number
  agreement_pct: number
  avg_extra_findings: number
}

export interface EphemeralLLMInput {
  provider_type: ProviderType
  provider_name: string
  base_url: string
  model_name: string
  api_key?: string
}

export interface SubmitAuditPayload {
  component_name: string
  file_type?: FileType
  source_code: string
  rule_profile_id?: string
  llm_config_id?: string
  ephemeral_llm?: EphemeralLLMInput
}

export interface SourceCheckIssue {
  rule_code: string
  title: string
  line_start: number | null
  rationale: string
  suggested_fix: string | null
}

export interface SourceCheckResult {
  valid: boolean
  file_type: FileType | null
  line_count: number
  issues: SourceCheckIssue[]
}

from typing import Any, Literal

from pydantic import BaseModel, Field

FileType = Literal["vue_sfc", "scss", "typescript"]
SeverityLevel = Literal["critical", "high", "medium", "low", "info"]
IssueCategory = Literal["accessibility", "best_practice", "style", "compilation_error"]
WCAGLevel = Literal["A", "AA", "AAA"]
TestFramework = Literal["vitest", "jest"]
ProviderType = Literal["remote_api", "local_ollama", "offline_ast"]


class ParseRequest(BaseModel):
    component_name: str = Field(..., min_length=1, max_length=150)
    file_type: FileType
    source_code: str = Field(..., min_length=1)


class SourceCheckRequest(BaseModel):
    filename: str = Field("", max_length=150)
    source_code: str = Field(..., min_length=1, max_length=512 * 1024)


class SourceCheckResponse(BaseModel):
    valid: bool
    file_type: FileType | None
    line_count: int
    issues: list["AuditIssueSchema"] = Field(default_factory=list)


class TemplateElement(BaseModel):
    tag: str
    line: int
    attributes: dict[str, str] = Field(default_factory=dict)
    events: list[str] = Field(default_factory=list)
    aria_attributes: list[str] = Field(default_factory=list)
    has_keyboard_handler: bool = False
    tabindex: str | None = None
    has_alt: bool | None = None
    has_v_for: bool = False
    has_key: bool = False


class TemplateIR(BaseModel):
    start_line: int = 1
    elements: list[TemplateElement] = Field(default_factory=list)
    conditional_branches: list[str] = Field(default_factory=list)
    form_inputs_without_labels: list[int] = Field(default_factory=list)


class PropSymbol(BaseModel):
    name: str
    type: str = "unknown"
    required: bool = False
    has_default: bool = False
    line: int


class ScriptIR(BaseModel):
    lang: str = "js"
    is_script_setup: bool = False
    start_line: int = 1
    props: list[PropSymbol] = Field(default_factory=list)
    emits: list[str] = Field(default_factory=list)
    has_typed_emits: bool = False
    reactive_primitives: list[str] = Field(default_factory=list)
    any_type_lines: list[int] = Field(default_factory=list)
    potential_reactivity_issues: list[str] = Field(default_factory=list)


class ColorDeclaration(BaseModel):
    selector: str
    color: str
    background: str
    contrast_ratio: float | None = None
    passes_wcag_aa: bool | None = None
    passes_wcag_aaa: bool | None = None
    line: int


class StyleIR(BaseModel):
    lang: str = "css"
    scoped: bool = False
    start_line: int = 1
    selectors: list[str] = Field(default_factory=list)
    color_declarations: list[ColorDeclaration] = Field(default_factory=list)
    outline_none_lines: list[int] = Field(default_factory=list)


class AuditIssueSchema(BaseModel):
    category: IssueCategory
    severity: SeverityLevel
    rule_code: str
    title: str
    line_start: int | None = None
    line_end: int | None = None
    code_snippet: str | None = None
    suggested_fix: str | None = None
    rationale: str
    wcag_criterion: str | None = None


class ComponentIR(BaseModel):
    component_name: str
    file_type: FileType
    total_lines: int
    template_ir: TemplateIR | None = None
    script_ir: ScriptIR | None = None
    style_ir: StyleIR | None = None
    deterministic_issues: list[AuditIssueSchema] = Field(default_factory=list)


class RuleProfilePayload(BaseModel):
    name: str = "Strict Vue 3 + WCAG 2.1 AA"
    wcag_level: WCAGLevel = "AA"
    test_runner: TestFramework = "vitest"
    rules_json: dict[str, Any] = Field(default_factory=dict)


class LLMRuntimeConfig(BaseModel):
    provider_type: ProviderType = "local_ollama"
    provider_name: str = "ollama"
    base_url: str = "http://host.docker.internal:11434/v1"
    model_name: str = "qwen2.5-coder:7b"
    api_key: str | None = None


class AnalyzeRequest(BaseModel):
    component_name: str = Field(..., min_length=1, max_length=150)
    file_type: FileType
    source_code: str = Field(..., min_length=1)
    rule_profile: RuleProfilePayload = Field(default_factory=RuleProfilePayload)
    llm_config: LLMRuntimeConfig = Field(default_factory=LLMRuntimeConfig)


class AnalyzeResponse(BaseModel):
    llm_provider_used: str
    llm_model_used: str
    accessibility_score: int = Field(..., ge=0, le=100)
    best_practice_score: int = Field(..., ge=0, le=100)
    overall_score: int = Field(..., ge=0, le=100)
    summary_markdown: str
    ast_ir: ComponentIR
    issues: list[AuditIssueSchema]
    generated_test_code: str
    test_framework: TestFramework
    processing_time_ms: int
    # Agreement with the deterministic tree (LLM engines only; None otherwise).
    det_issue_count: int | None = None
    det_confirmed_count: int | None = None
    llm_extra_count: int | None = None


class OllamaModelsRequest(BaseModel):
    base_url: str = Field(default="http://host.docker.internal:11434")


class LLMTestConnectionRequest(BaseModel):
    provider_type: ProviderType
    provider_name: str = "custom"
    base_url: str
    model_name: str = ""
    api_key: str | None = None


class LLMTestConnectionResponse(BaseModel):
    ok: bool
    model_available: bool = True
    status: Literal["active", "inactive"] = "active"
    provider_type: ProviderType
    message: str
    latency_ms: int
    models: list[str] = Field(default_factory=list)


class HealthResponse(BaseModel):
    status: str
    service: str
    tree_sitter_ready: bool


SourceCheckResponse.model_rebuild()

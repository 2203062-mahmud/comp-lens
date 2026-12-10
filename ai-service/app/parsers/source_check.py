"""Fast validation of a submitted file: what language is it, and will it compile?"""

import re

from app.parsers.sfc_splitter import split_vue_sfc
from app.parsers.syntax_check import collect_syntax_issues
from app.parsers.ts_ast import _TS_LANGUAGE
from app.schemas.audit import AuditIssueSchema, FileType, SourceCheckResponse

_EXTENSIONS: dict[str, FileType] = {".vue": "vue_sfc", ".ts": "typescript", ".scss": "scss", ".css": "scss"}
_VUE_BLOCK_RE = re.compile(r"^\s*<(template|script|style)\b", re.MULTILINE)
_SCRIPT_RE = re.compile(
    r"^\s*(import|export|const|let|var|function|async|interface|type|class|enum|declare)\b|^\s*///\s*<reference|=>",
    re.MULTILINE,
)
_STYLE_RE = re.compile(
    r"^\s*(@use|@import\s+['\"]|@mixin|@include|@media|@keyframes|\$[\w-]+\s*:)"
    r"|^[^=\n(]*\{\s*$[\s\S]*?^\s*[\w-]+\s*:\s*[^;{}]+;"
    r"|^[^=\n(]*\{\s*[\w-]+\s*:\s*[^{}]+\}",
    re.MULTILINE,
)


def detect_file_type(filename: str, source: str) -> FileType | None:
    """A recognised file extension wins; pasted code without one is identified by its content."""
    lower = filename.lower().strip()
    for extension, file_type in _EXTENSIONS.items():
        if lower.endswith(extension):
            return file_type
    if _VUE_BLOCK_RE.search(source) or source.lstrip().startswith("<"):
        return "vue_sfc"
    if _SCRIPT_RE.search(source):
        return "typescript"
    if _STYLE_RE.search(source):
        return "scss"
    return None


def _file_issue(title: str, detail: str, fix: str, line: int = 1) -> AuditIssueSchema:
    return AuditIssueSchema(
        category="compilation_error",
        severity="critical",
        rule_code="INVALID-FILE",
        title=title,
        line_start=line,
        line_end=line,
        rationale=detail,
        suggested_fix=fix,
    )


def _check_vue_blocks(source: str) -> list[AuditIssueSchema]:
    """A component needs a template or script, and every top-level block must be closed."""
    issues: list[AuditIssueSchema] = []
    text = re.sub(r"<!--.*?-->", lambda m: re.sub(r"[^\n]", " ", m.group(0)), source, flags=re.DOTALL)
    if not re.search(r"^\s*<(template|script)\b", text, re.MULTILINE):
        issues.append(
            _file_issue(
                "No <template> or <script> block",
                "This does not look like a complete Vue single-file component.",
                "Wrap the markup in <template> ... </template> or add a <script setup> block.",
            )
        )
    for tag in ("template", "script", "style"):
        opened = list(re.finditer(rf"^\s*<{tag}\b[^>]*(?<!/)>", text, re.MULTILINE))
        closed = len(re.findall(rf"</{tag}\s*>", text))
        if opened and closed == 0:
            line = text.count("\n", 0, opened[0].end()) + 1
            issues.append(
                _file_issue(
                    f"<{tag}> block is never closed",
                    f"The <{tag}> block opened on line {line} has no </{tag}>.",
                    f"Add </{tag}> where the block ends.",
                    line,
                )
            )
    return issues


def check_source(filename: str, source_code: str) -> SourceCheckResponse:
    line_count = max(1, len(source_code.splitlines()))

    def result(file_type: FileType | None, issues: list[AuditIssueSchema]) -> SourceCheckResponse:
        return SourceCheckResponse(
            valid=not issues, file_type=file_type, line_count=line_count, issues=issues
        )

    if "\x00" in source_code or source_code.count("�") > 5:
        return result(None, [_file_issue(
            "This is not a text file",
            "The content looks like a binary or wrongly encoded file.",
            "Upload a .vue, .ts or .scss source file saved as UTF-8.",
        )])

    file_type = detect_file_type(filename, source_code)
    if file_type is None:
        return result(None, [_file_issue(
            "Not recognised as Vue, TypeScript or SCSS",
            "No component blocks, script statements or style rules were found.",
            "Paste the whole source of a .vue, .ts or .scss file.",
        )])

    split = split_vue_sfc(source_code) if file_type == "vue_sfc" else None
    issues = _check_vue_blocks(source_code) if split is not None else []
    issues += collect_syntax_issues(
        file_type=file_type,
        source_code=source_code,
        split=split,
        script_language=_TS_LANGUAGE,
    )
    return result(file_type, sorted(issues, key=lambda i: i.line_start or 0))

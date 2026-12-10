import asyncio
import json
import re
import time
from collections.abc import AsyncIterator
from typing import Any

import httpx
from pydantic import BaseModel, Field, ValidationError
from pydantic_ai import Agent, PromptedOutput
from pydantic_ai.settings import ModelSettings

from app.llm.prompts import (
    AUDIT_SYSTEM_PROMPT,
    LOCAL_OLLAMA_AUDIT_SYSTEM_PROMPT,
    LOCAL_OLLAMA_TEST_SYSTEM_PROMPT,
    build_user_prompt,
    generate_test_skeleton,
    strip_code_fences,
)
from app.llm.provider import (
    build_openai_compatible_model,
    ensure_ollama_ready,
    normalize_ollama_url,
)
from app.parsers.ir_builder import build_component_ir
from app.schemas.audit import (
    AnalyzeRequest,
    AnalyzeResponse,
    AuditIssueSchema,
    ComponentIR,
    RuleProfilePayload,
)

_SEVERITY_WEIGHTS: dict[str, int] = {
    "critical": 22,
    "high": 14,
    "medium": 8,
    "low": 4,
    "info": 1,
}


class LLMAuditOutput(BaseModel):
    """Structured schema enforced by PydanticAI v2 with automatic validation retries."""

    accessibility_score: int = Field(..., ge=0, le=100)
    best_practice_score: int = Field(..., ge=0, le=100)
    summary_markdown: str = Field(..., min_length=10)
    issues: list[AuditIssueSchema] = Field(default_factory=list)
    generated_test_code: str = Field(..., min_length=10)


def filter_issues_by_rule_profile(
    issues: list[AuditIssueSchema],
    rule_profile: RuleProfilePayload,
) -> list[AuditIssueSchema]:
    """Filter out issues whose `rule_code` is explicitly disabled (`false`) in `rule_profile.rules_json`."""
    rules_map = rule_profile.rules_json or {}
    filtered: list[AuditIssueSchema] = []
    for issue in issues:
        rule_setting = rules_map.get(issue.rule_code)
        if rule_setting is False:
            continue
        if isinstance(rule_setting, dict) and rule_setting.get("enabled") is False:
            continue
        if isinstance(rule_setting, dict) and rule_setting.get("severity") in _SEVERITY_WEIGHTS:
            issue = issue.model_copy(update={"severity": rule_setting["severity"]})
        filtered.append(issue)
    return filtered


def compute_scores_from_issues(issues: list[AuditIssueSchema]) -> tuple[int, int, int]:
    a11y_penalty = sum(
        _SEVERITY_WEIGHTS.get(i.severity, 5) for i in issues if i.category == "accessibility"
    )
    bp_penalty = sum(
        _SEVERITY_WEIGHTS.get(i.severity, 5)
        for i in issues
        if i.category in ("best_practice", "style")
    )
    a11y_score = max(0, min(100, 100 - a11y_penalty))
    bp_score = max(0, min(100, 100 - bp_penalty))
    overall = round((a11y_score * 0.55) + (bp_score * 0.45))
    return a11y_score, bp_score, overall


def build_markdown_summary(
    component_name: str,
    ir: ComponentIR,
    issues: list[AuditIssueSchema],
    a11y_score: int,
    bp_score: int,
    overall_score: int,
    wcag_level: str,
) -> str:
    a11y_count = sum(1 for i in issues if i.category == "accessibility")
    bp_count = sum(1 for i in issues if i.category != "accessibility")
    crit_count = sum(1 for i in issues if i.severity in ("critical", "high"))

    status_label = (
        "Pass — Ready for PR"
        if overall_score >= 85 and crit_count == 0
        else ("Needs Attention" if overall_score >= 60 else "Action Required Before Merge")
    )

    props_count = len(ir.script_ir.props) if ir.script_ir else 0
    emits_count = len(ir.script_ir.emits) if ir.script_ir else 0

    return (
        f"### Executive Audit Summary — `{component_name}`\n\n"
        f"- **Quality Gate Status:** {status_label} (**{overall_score}/100**)\n"
        f"- **WCAG 2.1 {wcag_level} Accessibility:** **{a11y_score}/100** ({a11y_count} finding(s))\n"
        f"- **Vue 3 / TypeScript / SCSS Best Practices:** **{bp_score}/100** ({bp_count} finding(s))\n"
        f"- **AST Footprint:** {ir.total_lines} lines, {props_count} prop(s), {emits_count} emitted event(s)\n"
    )


def build_compile_error_summary(component_name: str, issues: list[AuditIssueSchema]) -> str:
    """Summary for files that do not compile: list each error and say what to do next."""
    count = len(issues)
    lines = [
        f"### Compilation Failed — `{component_name}`",
        "",
        (
            f"This file has **{count} compilation error{'s' if count != 1 else ''}**. "
            "Accessibility and best-practice review was skipped, and no scores were calculated."
        ),
        "",
        "**Fix these, then re-upload the file and run the audit again:**",
        "",
    ]
    for issue in issues:
        location = f"line {issue.line_start}" if issue.line_start else "unknown line"
        lines.append(f"- **{location}** — {issue.title}. {issue.suggested_fix or ''}".rstrip())
    return "\n".join(lines)


def with_syntax_notice(summary: str, issues: list[AuditIssueSchema]) -> str:
    """Put a compile-error warning at the top of the summary when the file does not compile."""
    syntax = [i for i in issues if i.rule_code == "SYNTAX-ERROR"]
    if not syntax:
        return summary
    count = len(syntax)
    notice = (
        f"> **Fix {count} compile error{'s' if count != 1 else ''} first.** "
        "This file does not compile, so the other findings below may be unreliable.\n\n"
    )
    return notice + summary


def compute_tree_agreement(
    deterministic: list[AuditIssueSchema],
    llm_issues: list[AuditIssueSchema],
) -> tuple[int, int, int]:
    """Compare LLM findings with the deterministic tree, matched by rule code.

    Returns (tree_rule_types, tree_rule_types_confirmed_by_llm, llm_only_findings).
    """
    det_codes = {i.rule_code.lower() for i in deterministic}
    llm_codes = {i.rule_code.lower() for i in llm_issues}
    confirmed = len(det_codes & llm_codes)
    extra = sum(1 for i in llm_issues if i.rule_code.lower() not in det_codes)
    return len(det_codes), confirmed, extra


def merge_deterministic_and_llm_issues(
    deterministic: list[AuditIssueSchema],
    llm_issues: list[AuditIssueSchema],
    total_lines: int,
) -> list[AuditIssueSchema]:
    """Preserve deterministic AST findings (exact contrast math, line-mapped DOM checks) and deduplicate LLM findings."""
    merged: list[AuditIssueSchema] = list(deterministic)
    seen_keys: set[tuple[str, int | None]] = {
        (i.rule_code.lower(), i.line_start) for i in deterministic
    }

    for item in llm_issues:
        line_start = item.line_start
        line_end = item.line_end
        if line_start is not None:
            line_start = max(1, min(total_lines, line_start))
        if line_end is not None:
            line_end = max(line_start or 1, min(total_lines, line_end))

        normalized = item.model_copy(update={"line_start": line_start, "line_end": line_end})
        dedup_key = (normalized.rule_code.lower(), normalized.line_start)
        if dedup_key not in seen_keys:
            seen_keys.add(dedup_key)
            merged.append(normalized)

    severity_rank = {"critical": 0, "high": 1, "medium": 2, "low": 3, "info": 4}
    merged.sort(key=lambda x: (severity_rank.get(x.severity, 5), x.line_start or 999999))
    return merged


def _salvage_truncated_json(text: str) -> dict[str, Any] | None:
    """Recover complete issue objects from a reply cut off before its closing brackets."""
    issues_at = text.find('"issues"')
    if issues_at == -1:
        return None
    start = text.find("[", issues_at)
    if start == -1:
        return None

    decoder = json.JSONDecoder()
    issues: list[Any] = []
    pos = start + 1
    while pos < len(text):
        while pos < len(text) and text[pos] in " \r\n\t,":
            pos += 1
        if pos >= len(text) or text[pos] == "]":
            break
        try:
            item, pos = decoder.raw_decode(text, pos)
        except json.JSONDecodeError:
            break  # the item at this point was cut off; keep what we have
        issues.append(item)

    data: dict[str, Any] = {"issues": issues}
    for key in ("accessibility_score", "best_practice_score"):
        match = re.search(rf'"{key}"\s*:\s*(\d+)', text)
        if match:
            data[key] = int(match.group(1))
    return data


def _parse_local_ollama_json(raw_text: str) -> tuple[int | None, int | None, str | None, list[AuditIssueSchema]]:
    """Resiliently parse JSON returned by a local Ollama model, salvaging valid issue items."""
    cleaned = strip_code_fences(raw_text)
    try:
        data = json.loads(cleaned)
    except json.JSONDecodeError:
        # Small local models often hit the token limit mid-reply. Keep every complete finding.
        data = _salvage_truncated_json(cleaned)
        if data is None:
            return None, None, None, []

    if not isinstance(data, dict):
        return None, None, None, []

    a11y = data.get("accessibility_score")
    bp = data.get("best_practice_score")
    a11y_int = int(a11y) if isinstance(a11y, int | float) and 0 <= a11y <= 100 else None
    bp_int = int(bp) if isinstance(bp, int | float) and 0 <= bp <= 100 else None
    summary = str(data.get("summary_markdown", "")).strip() or None

    valid_issues: list[AuditIssueSchema] = []
    raw_issues = data.get("issues", [])
    if isinstance(raw_issues, list):
        for raw_item in raw_issues:
            if not isinstance(raw_item, dict):
                continue
            # Normalize common minor local-model field variations gracefully
            cat = str(raw_item.get("category", "best_practice")).lower().strip()
            if cat not in ("accessibility", "best_practice", "style"):
                cat = "accessibility" if "wcag" in str(raw_item.get("rule_code", "")).lower() else "best_practice"
            sev = str(raw_item.get("severity", "medium")).lower().strip()
            if sev not in _SEVERITY_WEIGHTS:
                sev = "medium"

            candidate = {
                "category": cat,
                "severity": sev,
                "rule_code": str(raw_item.get("rule_code") or "ai-review-finding")[:60],
                "title": str(raw_item.get("title") or "Code quality finding")[:200],
                "line_start": raw_item.get("line_start") if isinstance(raw_item.get("line_start"), int) else None,
                "line_end": raw_item.get("line_end") if isinstance(raw_item.get("line_end"), int) else None,
                "code_snippet": str(raw_item["code_snippet"]) if raw_item.get("code_snippet") else None,
                "suggested_fix": str(raw_item["suggested_fix"]) if raw_item.get("suggested_fix") else None,
                "rationale": str(
                    raw_item.get("rationale")
                    or "Addressing this finding improves component accessibility and maintainability."
                ),
                "wcag_criterion": str(raw_item["wcag_criterion"]) if raw_item.get("wcag_criterion") else None,
            }
            try:
                valid_issues.append(AuditIssueSchema.model_validate(candidate))
            except ValidationError:
                continue

    return a11y_int, bp_int, summary, valid_issues


async def _stream_ollama_chat(
    ollama_root: str,
    model_name: str,
    system_prompt: str,
    user_prompt: str,
    json_mode: bool,
    num_predict: int,
) -> AsyncIterator[tuple[int, str]]:
    """Stream tokens from Ollama `/api/chat`, yielding `(token_count, accumulated_text)` periodically."""
    payload: dict[str, Any] = {
        "model": model_name,
        "stream": True,
        "messages": [
            {"role": "system", "content": system_prompt},
            {"role": "user", "content": user_prompt},
        ],
        "options": {
            "temperature": 0.1,
            "num_ctx": 4096,
            "num_predict": num_predict,
        },
    }
    if json_mode:
        payload["format"] = "json"

    timeout = httpx.Timeout(540.0, connect=5.0)
    chunks: list[str] = []
    token_count = 0

    async with (
        httpx.AsyncClient(timeout=timeout) as client,
        client.stream("POST", f"{ollama_root}/api/chat", json=payload) as resp,
    ):
        resp.raise_for_status()
        async for line in resp.aiter_lines():
            if not line.strip():
                continue
            try:
                obj = json.loads(line)
            except json.JSONDecodeError:
                continue
            piece = obj.get("message", {}).get("content", "")
            if piece:
                chunks.append(piece)
                token_count += 1
                if token_count == 1 or token_count % 25 == 0:
                    yield token_count, "".join(chunks)
            if obj.get("done"):
                break

    yield token_count, "".join(chunks)


def _progress_event(stage: str, percent: int, message: str) -> dict[str, Any]:
    return {
        "type": "progress",
        "stage": stage,
        "percent": percent,
        "message": message,
    }


async def run_analysis_pipeline_stream(
    req: AnalyzeRequest,
    custom_model: object | None = None,
) -> AsyncIterator[dict[str, Any]]:
    """Execute full AST + LLM audit pipeline while yielding live stage & inference progress events."""
    started = time.perf_counter()

    yield _progress_event(
        "INITIALIZING",
        8,
        f"Initializing audit session and verifying '{req.llm_config.provider_name}' provider readiness...",
    )

    effective_cfg = req.llm_config
    if custom_model is None and effective_cfg.provider_type == "local_ollama":
        resolved_model_tag = await ensure_ollama_ready(
            effective_cfg.base_url,
            effective_cfg.model_name,
        )
        effective_cfg = effective_cfg.model_copy(update={"model_name": resolved_model_tag})
        yield _progress_event(
            "INITIALIZING",
            14,
            f"Verified Local Ollama daemon and resolved target model '{resolved_model_tag}'.",
        )

    yield _progress_event(
        "PARSING",
        22,
        f"Splitting '{req.component_name}' blocks and constructing Tree-sitter syntax trees...",
    )

    ir = build_component_ir(
        component_name=req.component_name,
        file_type=req.file_type,
        source_code=req.source_code,
        wcag_level=req.rule_profile.wcag_level,
    )
    filtered_deterministic = filter_issues_by_rule_profile(ir.deterministic_issues, req.rule_profile)
    ir = ir.model_copy(update={"deterministic_issues": filtered_deterministic})

    yield _progress_event(
        "STATIC_PRECHECK",
        35,
        (
            f"Completed deterministic WCAG 2.1 luminance & static AST analysis across {ir.total_lines} lines "
            f"({len(filtered_deterministic)} baseline finding(s) mapped)."
        ),
    )

    # Compilation errors stop the audit: the other checks are unreliable on code that does not compile.
    compile_issues = [i for i in filtered_deterministic if i.category == "compilation_error"]
    if compile_issues:
        yield _progress_event(
            "STATIC_PRECHECK",
            60,
            f"Found {len(compile_issues)} compilation error(s). Stopping before the review. Fix them and re-run the audit.",
        )
        elapsed_ms = max(1, int((time.perf_counter() - started) * 1000))
        response = AnalyzeResponse(
            llm_provider_used=effective_cfg.provider_name if effective_cfg.provider_type != "offline_ast" else "offline_ast",
            llm_model_used=effective_cfg.model_name or "complens-ast-engine",
            accessibility_score=0,
            best_practice_score=0,
            overall_score=0,
            summary_markdown=build_compile_error_summary(req.component_name, compile_issues),
            ast_ir=ir,
            issues=compile_issues,
            generated_test_code="// Not generated: fix the compilation errors and re-run the audit.",
            test_framework=req.rule_profile.test_runner,
            processing_time_ms=elapsed_ms,
        )
        yield {"type": "result", "data": response.model_dump()}
        return

    # Mode 1: Deterministic Offline AST Engine
    if effective_cfg.provider_type == "offline_ast" and custom_model is None:
        yield _progress_event(
            "TEST_GEN",
            78,
            f"Synthesizing runnable {req.rule_profile.test_runner} unit test suite from extracted AST symbols...",
        )
        a11y_score, bp_score, overall_score = compute_scores_from_issues(filtered_deterministic)
        summary = build_markdown_summary(
            component_name=req.component_name,
            ir=ir,
            issues=filtered_deterministic,
            a11y_score=a11y_score,
            bp_score=bp_score,
            overall_score=overall_score,
            wcag_level=req.rule_profile.wcag_level,
        )
        test_code = generate_test_skeleton(
            component_name=req.component_name,
            ir=ir,
            framework=req.rule_profile.test_runner,
        )
        yield _progress_event(
            "FINALIZING",
            94,
            "Computing weighted compliance scores and compiling final audit report...",
        )
        elapsed_ms = max(1, int((time.perf_counter() - started) * 1000))
        response = AnalyzeResponse(
            llm_provider_used="offline_ast",
            llm_model_used=effective_cfg.model_name or "complens-ast-engine",
            accessibility_score=a11y_score,
            best_practice_score=bp_score,
            overall_score=overall_score,
            summary_markdown=with_syntax_notice(summary, filtered_deterministic),
            ast_ir=ir,
            issues=filtered_deterministic,
            generated_test_code=test_code,
            test_framework=req.rule_profile.test_runner,
            processing_time_ms=elapsed_ms,
        )
        yield {"type": "result", "data": response.model_dump()}
        return

    user_prompt = build_user_prompt(
        component_name=req.component_name,
        source_code=req.source_code,
        ir=ir,
        rule_profile=req.rule_profile,
    )

    # Mode 2A: Optimized Two-Stage Streaming Local Ollama Pipeline (4K context friendly, GBNF JSON grammar)
    if effective_cfg.provider_type == "local_ollama" and custom_model is None:
        ollama_root = normalize_ollama_url(effective_cfg.base_url, with_v1=False)
        yield _progress_event(
            "WCAG_AUDIT",
            46,
            f"Loading '{effective_cfg.model_name}' and initiating WCAG 2.1 {req.rule_profile.wcag_level} semantic audit pass...",
        )

        raw_audit_json = ""
        last_pct = 46
        async for tok_count, partial_text in _stream_ollama_chat(
            ollama_root=ollama_root,
            model_name=effective_cfg.model_name,
            system_prompt=LOCAL_OLLAMA_AUDIT_SYSTEM_PROMPT,
            user_prompt=user_prompt,
            json_mode=True,
            num_predict=650,
        ):
            raw_audit_json = partial_text
            if tok_count == 1:
                yield _progress_event(
                    "WCAG_AUDIT",
                    52,
                    f"Model '{effective_cfg.model_name}' active — evaluating DOM semantics and ARIA compliance...",
                )
            elif tok_count >= 50:
                stage_name = "WCAG_AUDIT" if tok_count < 175 else "BEST_PRACTICES"
                next_pct = min(74, 52 + (tok_count // 25) * 3)
                if next_pct > last_pct:
                    last_pct = next_pct
                    phase_desc = (
                        f"Evaluating WCAG 2.1 accessibility semantics ({tok_count} tokens generated)..."
                        if stage_name == "WCAG_AUDIT"
                        else f"Auditing Vue 3 reactivity, TypeScript types & SCSS scoping ({tok_count} tokens generated)..."
                    )
                    yield _progress_event(stage_name, next_pct, phase_desc)

        llm_a11y, llm_bp, llm_summary, raw_llm_issues = _parse_local_ollama_json(raw_audit_json)
        filtered_llm_issues = filter_issues_by_rule_profile(raw_llm_issues, req.rule_profile)
        det_n, det_confirmed, llm_extra = compute_tree_agreement(filtered_deterministic, filtered_llm_issues)
        merged_issues = merge_deterministic_and_llm_issues(
            deterministic=filtered_deterministic,
            llm_issues=filtered_llm_issues,
            total_lines=ir.total_lines,
        )

        yield _progress_event(
            "TEST_GEN",
            80,
            f"Synthesizing {req.rule_profile.test_runner.upper()} unit test specification for '{req.component_name}'...",
        )

        baseline_test_code = generate_test_skeleton(
            component_name=req.component_name,
            ir=ir,
            framework=req.rule_profile.test_runner,
        )
        test_prompt = (
            f"Generate a concise, runnable `{req.rule_profile.test_runner}` unit test file for `{req.component_name}` "
            f"refining this baseline skeleton:\n\n{baseline_test_code}\n\n"
            f"Component source:\n{req.source_code[:1800]}"
        )

        generated_spec = ""
        try:
            async for tok_count, partial_spec in _stream_ollama_chat(
                ollama_root=ollama_root,
                model_name=effective_cfg.model_name,
                system_prompt=LOCAL_OLLAMA_TEST_SYSTEM_PROMPT,
                user_prompt=test_prompt,
                json_mode=False,
                num_predict=450,
            ):
                generated_spec = partial_spec
                if tok_count > 0 and tok_count % 50 == 0:
                    pct = min(91, 80 + (tok_count // 50) * 3)
                    yield _progress_event(
                        "TEST_GEN",
                        pct,
                        f"Generating {req.rule_profile.test_runner} assertions for props, events & branches ({tok_count} tokens)...",
                    )
        except httpx.HTTPError:
            generated_spec = ""

        cleaned_spec = strip_code_fences(generated_spec)
        if "describe(" not in cleaned_spec or ("it(" not in cleaned_spec and "test(" not in cleaned_spec):
            cleaned_spec = baseline_test_code

        yield _progress_event(
            "FINALIZING",
            95,
            "Reconciling static AST findings with local LLM analysis and computing compliance scores...",
        )

        det_a11y, det_bp, _ = compute_scores_from_issues(merged_issues)
        a11y_score = min(llm_a11y, det_a11y) if (llm_a11y is not None and merged_issues) else (llm_a11y if llm_a11y is not None else det_a11y)
        bp_score = min(llm_bp, det_bp) if (llm_bp is not None and merged_issues) else (llm_bp if llm_bp is not None else det_bp)
        overall_score = round((a11y_score * 0.55) + (bp_score * 0.45))

        final_summary = llm_summary or build_markdown_summary(
            component_name=req.component_name,
            ir=ir,
            issues=merged_issues,
            a11y_score=a11y_score,
            bp_score=bp_score,
            overall_score=overall_score,
            wcag_level=req.rule_profile.wcag_level,
        )

        elapsed_ms = max(1, int((time.perf_counter() - started) * 1000))
        response = AnalyzeResponse(
            llm_provider_used=effective_cfg.provider_name,
            llm_model_used=effective_cfg.model_name,
            accessibility_score=a11y_score,
            best_practice_score=bp_score,
            overall_score=overall_score,
            summary_markdown=with_syntax_notice(final_summary, merged_issues),
            ast_ir=ir,
            issues=merged_issues,
            generated_test_code=cleaned_spec,
            test_framework=req.rule_profile.test_runner,
            processing_time_ms=elapsed_ms,
            det_issue_count=det_n,
            det_confirmed_count=det_confirmed,
            llm_extra_count=llm_extra,
        )
        yield {"type": "result", "data": response.model_dump()}
        return

    # Mode 2B: Remote Cloud API (BYOK) / Custom TestModel via PydanticAI v2
    yield _progress_event(
        "WCAG_AUDIT",
        52,
        f"Dispatching structured WCAG 2.1 & Vue/TypeScript reasoning pass to '{effective_cfg.model_name}'...",
    )
    model = custom_model if custom_model is not None else build_openai_compatible_model(effective_cfg)
    agent: Agent[None, LLMAuditOutput] = Agent(
        model=model,  # type: ignore[arg-type]
        # PromptedOutput asks for JSON in the reply text instead of a tool call.
        # Some Groq-hosted models (e.g. gpt-oss) emit malformed tool-call arguments,
        # which Groq rejects with a 400 before PydanticAI can retry.
        output_type=PromptedOutput(LLMAuditOutput),
        system_prompt=AUDIT_SYSTEM_PROMPT,
        # Reasoning models share this budget between hidden reasoning and the JSON reply.
        model_settings=ModelSettings(max_tokens=16384),
        retries=2,
    )

    # Stream a heartbeat while the remote model is thinking, so the UI reflects real
    # elapsed time instead of a guessed percentage. The percent stays at the stage start.
    call_started = time.perf_counter()
    run_task = asyncio.ensure_future(agent.run(user_prompt))
    while True:
        done, _ = await asyncio.wait({run_task}, timeout=2.0)
        if done:
            break
        waited = int(time.perf_counter() - call_started)
        yield _progress_event(
            "WCAG_AUDIT",
            52,
            f"Waiting for '{effective_cfg.model_name}' to return the audit ({waited}s elapsed)...",
        )
    result = run_task.result()
    llm_out = result.output

    yield _progress_event(
        "TEST_GEN",
        84,
        f"Validating generated {req.rule_profile.test_runner} specification and merging deterministic AST checks...",
    )

    filtered_llm_issues = filter_issues_by_rule_profile(llm_out.issues, req.rule_profile)
    det_n, det_confirmed, llm_extra = compute_tree_agreement(filtered_deterministic, filtered_llm_issues)
    merged_issues = merge_deterministic_and_llm_issues(
        deterministic=filtered_deterministic,
        llm_issues=filtered_llm_issues,
        total_lines=ir.total_lines,
    )

    det_a11y, det_bp, _ = compute_scores_from_issues(merged_issues)
    a11y_score = min(llm_out.accessibility_score, det_a11y) if merged_issues else llm_out.accessibility_score
    bp_score = min(llm_out.best_practice_score, det_bp) if merged_issues else llm_out.best_practice_score
    overall_score = round((a11y_score * 0.55) + (bp_score * 0.45))

    test_code = strip_code_fences(llm_out.generated_test_code)
    if not test_code:
        test_code = generate_test_skeleton(
            component_name=req.component_name,
            ir=ir,
            framework=req.rule_profile.test_runner,
        )

    yield _progress_event(
        "FINALIZING",
        95,
        "Computing weighted compliance scores and finalizing audit report...",
    )

    elapsed_ms = max(1, int((time.perf_counter() - started) * 1000))
    response = AnalyzeResponse(
        llm_provider_used=effective_cfg.provider_name,
        llm_model_used=effective_cfg.model_name,
        accessibility_score=a11y_score,
        best_practice_score=bp_score,
        overall_score=overall_score,
        summary_markdown=with_syntax_notice(llm_out.summary_markdown, merged_issues),
        ast_ir=ir,
        issues=merged_issues,
        generated_test_code=test_code,
        test_framework=req.rule_profile.test_runner,
        processing_time_ms=elapsed_ms,
        det_issue_count=det_n,
        det_confirmed_count=det_confirmed,
        llm_extra_count=llm_extra,
    )
    yield {"type": "result", "data": response.model_dump()}


async def run_analysis_pipeline(req: AnalyzeRequest, custom_model: object | None = None) -> AnalyzeResponse:
    """Execute the full pipeline and return the final validated AnalyzeResponse."""
    final_data: dict[str, Any] | None = None
    async for event in run_analysis_pipeline_stream(req, custom_model=custom_model):
        if event.get("type") == "result":
            final_data = event["data"]
    if final_data is None:
        raise RuntimeError("Analysis pipeline exited without producing a result.")
    return AnalyzeResponse.model_validate(final_data)

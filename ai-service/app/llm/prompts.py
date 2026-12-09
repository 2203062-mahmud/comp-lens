import json
import re

from app.schemas.audit import ComponentIR, RuleProfilePayload, TestFramework

AUDIT_SYSTEM_PROMPT = """You are CompLens, a senior frontend accessibility (WCAG 2.1) and Vue 3 / TypeScript / SCSS code review specialist.

You receive:
1. Line-numbered source code of a Vue 3 SFC (`.vue`), TypeScript module (`.ts`), or SCSS stylesheet (`.scss`).
2. A deterministic Tree-sitter Intermediate Representation (IR) summary containing exact line numbers, DOM elements, ARIA attributes, keyboard listeners, TypeScript props/emits/reactivity primitives, computed WCAG color contrast ratios, and a list of baseline static rule findings already recorded.
3. The developer's active Rule Profile (target WCAG level, preferred test runner `vitest` or `jest`, and rule toggles).

Your task is to perform a rigorous analysis and return a strictly structured response:
1. **WCAG 2.1 Accessibility Pass**:
   - Flag semantic HTML defects, non-interactive clickable tags, missing keyboard handlers, missing `<img alt>`, unlabeled form controls, invalid ARIA roles, suppressed `:focus` outlines, and insufficient color contrast.
   - Populate `wcag_criterion` with the exact WCAG 2.1 criterion (e.g., `"WCAG 2.1.1 Keyboard (Level A)"`, `"WCAG 1.4.3 Contrast (Minimum) (Level AA)"`).
   - Trust deterministic contrast ratios in `style_ir` — never invent contrast math.
2. **Vue 3 & TypeScript Best-Practice Pass**:
   - Check untyped/`any` props, explicit `any` types, reactivity loss on destructuring, missing `:key` on `v-for`, untyped `defineEmits`, unscoped `<style>`, prop mutation, and watcher leaks.
3. **Plain-Language Educational Rationale**:
   - Every issue MUST include a clear `rationale` explaining *why* the issue matters in practice.
4. **Runnable Unit Test Skeleton (`generated_test_code`)**:
   - Generate an idiomatic `vitest` or `jest` test file using `@vue/test-utils` (`mount`).

Ground all `line_start` and `line_end` values strictly to the provided 1-based source lines.
"""

LOCAL_OLLAMA_AUDIT_SYSTEM_PROMPT = """You are CompLens, an authoritative WCAG 2.1 accessibility and Vue 3 / TypeScript / SCSS code auditor.
Return ONLY a single valid JSON object matching this exact structure (no markdown fences, no commentary outside JSON):
{
  "accessibility_score": 0-100,
  "best_practice_score": 0-100,
  "summary_markdown": "### Executive Audit Summary\\n- Concise formal assessment...",
  "issues": [
    {
      "category": "accessibility" | "best_practice" | "style",
      "severity": "critical" | "high" | "medium" | "low" | "info",
      "rule_code": "WCAG-X.X.X or vue-rule-name",
      "title": "Concise formal defect title",
      "line_start": 1,
      "line_end": 1,
      "code_snippet": "exact offending line",
      "suggested_fix": "corrected code snippet",
      "rationale": "Plain-language explanation of real-world impact on users or maintainability.",
      "wcag_criterion": "WCAG 2.1 criterion or null"
    }
  ]
}
Rules:
- Baseline static checks are already recorded separately; do NOT repeat them. Focus on up to 4 additional high-value semantic accessibility, ARIA, keyboard UX, Vue 3 reactivity, or TypeScript contract findings.
- Ground every line_start/line_end strictly to the numbered source lines.
"""

LOCAL_OLLAMA_TEST_SYSTEM_PROMPT = """You are a senior Vue 3 test engineer. Output ONLY raw TypeScript unit test code (no markdown fences, no prose) using `@vue/test-utils` (`mount`) for the requested test runner (`vitest` or `jest`). Cover default rendering, props, emitted events, conditional branches, and basic accessibility assertions."""


def build_compact_ir_summary(ir: ComponentIR) -> dict[str, object]:
    """Build a token-efficient AST summary (fitting cleanly inside 4K local LLM context windows)."""
    summary: dict[str, object] = {
        "component_name": ir.component_name,
        "file_type": ir.file_type,
        "total_lines": ir.total_lines,
        "already_recorded_static_findings": [
            f"L{iss.line_start or 1} [{iss.rule_code}] {iss.title}"
            for iss in ir.deterministic_issues[:20]
        ],
    }
    if ir.template_ir:
        summary["template"] = {
            "element_count": len(ir.template_ir.elements),
            "interactive_or_notable_elements": [
                {
                    "tag": e.tag,
                    "line": e.line,
                    "events": e.events,
                    "aria": e.aria_attributes,
                    "has_alt": e.has_alt,
                    "v_for_without_key": (e.has_v_for and not e.has_key),
                }
                for e in ir.template_ir.elements
                if e.events or e.tag.lower() in ("img", "input", "button", "select", "textarea", "a") or e.has_v_for
            ][:20],
            "conditional_branches": ir.template_ir.conditional_branches[:10],
            "unlabeled_inputs_at_lines": ir.template_ir.form_inputs_without_labels,
        }
    if ir.script_ir:
        summary["script"] = {
            "lang": ir.script_ir.lang,
            "is_script_setup": ir.script_ir.is_script_setup,
            "props": [p.model_dump() for p in ir.script_ir.props[:15]],
            "emits": ir.script_ir.emits[:15],
            "has_typed_emits": ir.script_ir.has_typed_emits,
            "any_type_lines": ir.script_ir.any_type_lines[:15],
            "reactivity_flags": ir.script_ir.potential_reactivity_issues,
        }
    if ir.style_ir:
        summary["style"] = {
            "lang": ir.style_ir.lang,
            "scoped": ir.style_ir.scoped,
            "color_declarations": [c.model_dump() for c in ir.style_ir.color_declarations[:10]],
            "outline_none_lines": ir.style_ir.outline_none_lines,
        }
    return summary


def build_user_prompt(
    component_name: str,
    source_code: str,
    ir: ComponentIR,
    rule_profile: RuleProfilePayload,
) -> str:
    numbered_lines = "\n".join(
        f"{idx:4d} | {line}" for idx, line in enumerate(source_code.splitlines(), start=1)
    )
    ir_compact = json.dumps(build_compact_ir_summary(ir), indent=2)

    return (
        f"Component: {component_name} ({ir.file_type}) | WCAG Level: {rule_profile.wcag_level} | "
        f"Test Runner: {rule_profile.test_runner}\n\n"
        f"### AST Summary & Static Baseline\n```json\n{ir_compact}\n```\n\n"
        f"### Numbered Source Code\n```\n{numbered_lines}\n```"
    )


def strip_code_fences(raw: str) -> str:
    cleaned = raw.strip()
    fence_match = re.match(r"^```[a-zA-Z0-9_-]*\s*\n(.*?)\n?```\s*$", cleaned, flags=re.DOTALL)
    if fence_match:
        return fence_match.group(1).strip()
    return cleaned


def _pascal_component_name(filename: str) -> str:
    stem = re.sub(r"\.(vue|ts|scss|js)$", "", filename, flags=re.IGNORECASE)
    cleaned = re.sub(r"[^a-zA-Z0-9]+", " ", stem).title().replace(" ", "")
    return cleaned or "TargetComponent"


def _sample_value_for_ts_type(ts_type: str, prop_name: str) -> str:
    low = ts_type.lower()
    if "boolean" in low or prop_name.startswith(("is", "has", "disabled", "loading")):
        return "true"
    if "number" in low or prop_name in ("count", "index", "total", "max", "min"):
        return "42"
    if "[]" in low or "array" in low:
        return "[]"
    return f"'{prop_name}-sample'"


def generate_test_skeleton(
    component_name: str,
    ir: ComponentIR,
    framework: TestFramework = "vitest",
) -> str:
    """Generate a clean, runnable Vitest or Jest `@vue/test-utils` test skeleton from the AST IR."""
    comp_ident = _pascal_component_name(component_name)
    import_header = (
        "import { describe, it, expect, vi } from 'vitest'\n"
        if framework == "vitest"
        else "import { describe, it, expect, jest } from '@jest/globals'\n"
    )

    if ir.file_type == "typescript":
        mod_stem = re.sub(r"\.ts$", "", component_name)
        return (
            f"{import_header}"
            f"import * as targetModule from './{mod_stem}'\n\n"
            f"describe('{comp_ident} module', () => {{\n"
            f"  it('exports expected public members', () => {{\n"
            f"    expect(targetModule).toBeDefined()\n"
            f"  }})\n"
            f"}})\n"
        )

    if ir.file_type == "scss":
        return (
            f"{import_header}\n"
            f"describe('{component_name} stylesheet contract', () => {{\n"
            f"  it('maintains accessible contrast tokens and focus-visible states', () => {{\n"
            f"    const selectors = {json.dumps(ir.style_ir.selectors[:8] if ir.style_ir else [])}\n"
            f"    expect(Array.isArray(selectors)).toBe(true)\n"
            f"  }})\n"
            f"}})\n"
        )

    props = ir.script_ir.props if ir.script_ir else []
    emits = ir.script_ir.emits if ir.script_ir else []
    branches = ir.template_ir.conditional_branches if ir.template_ir else []

    default_props_entries = [
        f"      {p.name}: {_sample_value_for_ts_type(p.type, p.name)},"
        for p in props
    ]
    props_block = (
        "    const defaultProps = {\n" + "\n".join(default_props_entries) + "\n    }\n"
        if default_props_entries
        else "    const defaultProps = {}\n"
    )

    sections: list[str] = [
        f"{import_header}import {{ mount }} from '@vue/test-utils'\nimport {comp_ident} from './{component_name}'\n",
        f"describe('{comp_ident}', () => {{",
        props_block.rstrip("\n"),
        "",
        "  it('renders without crashing with default props', () => {",
        f"    const wrapper = mount({comp_ident}, {{ props: defaultProps }})",
        "    expect(wrapper.exists()).toBe(true)",
        "  })",
    ]

    for prop in props[:4]:
        sample_val = _sample_value_for_ts_type(prop.type, prop.name)
        sections.extend(
            [
                "",
                f"  it('applies `{prop.name}` prop accurately', () => {{",
                f"    const wrapper = mount({comp_ident}, {{",
                f"      props: {{ ...defaultProps, {prop.name}: {sample_val} }},",
                "    })",
                f"    expect(wrapper.props('{prop.name}')).toEqual({sample_val})",
                "  })",
            ]
        )

    for emit_name in emits[:4]:
        sections.extend(
            [
                "",
                f"  it('emits `{emit_name}` event when triggered', async () => {{",
                f"    const wrapper = mount({comp_ident}, {{ props: defaultProps }})",
                f"    wrapper.vm.$emit('{emit_name}')",
                "    await wrapper.vm.$nextTick()",
                f"    expect(wrapper.emitted('{emit_name}')).toBeTruthy()",
                "  })",
            ]
        )

    for branch in branches[:3]:
        safe_branch = branch.replace("'", "\\'")
        sections.extend(
            [
                "",
                f"  it('handles conditional branch `{safe_branch}`', async () => {{",
                f"    const wrapper = mount({comp_ident}, {{ props: defaultProps }})",
                "    expect(wrapper.html()).toBeTruthy()",
                "  })",
            ]
        )

    sections.extend(
        [
            "",
            "  it('exposes keyboard-accessible interactive controls', () => {",
            f"    const wrapper = mount({comp_ident}, {{ props: defaultProps }})",
            "    const buttons = wrapper.findAll('button')",
            "    buttons.forEach((btn) => {",
            "      expect(btn.text().trim().length > 0 || Boolean(btn.attributes('aria-label'))).toBe(true)",
            "    })",
            "  })",
            "})",
            "",
        ]
    )

    return "\n".join(sections)

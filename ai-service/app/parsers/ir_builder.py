from app.parsers.scss_ast import parse_scss_ast
from app.parsers.sfc_splitter import split_vue_sfc
from app.parsers.syntax_check import collect_syntax_issues
from app.parsers.template_ast import parse_template_ast
from app.parsers.ts_ast import _TS_LANGUAGE, parse_typescript_ast
from app.schemas.audit import AuditIssueSchema, ComponentIR, FileType

_NON_INTERACTIVE_CLICK_TAGS = {"div", "span", "li", "p", "section", "article", "header", "footer", "img"}


def _line_snippet(lines: list[str], line_num: int, context: int = 0) -> str:
    if not lines or line_num < 1 or line_num > len(lines):
        return ""
    start = max(0, line_num - 1 - context)
    end = min(len(lines), line_num + context)
    return "\n".join(lines[start:end]).strip()


def build_component_ir(
    component_name: str,
    file_type: FileType,
    source_code: str,
    wcag_level: str = "AA",
) -> ComponentIR:
    """Build a unified AST Intermediate Representation (IR) + deterministic static pre-checks."""
    lines = source_code.splitlines()
    total_lines = max(1, len(lines))

    template_ir = None
    split = None
    script_ir = None
    style_ir = None
    has_style_block = False

    if file_type == "vue_sfc":
        split = split_vue_sfc(source_code)
        if split.template is not None:
            template_ir = parse_template_ast(split.template.content, start_line=split.template.start_line)
        primary_script = split.primary_script
        if primary_script is not None:
            lang = primary_script.attrs.get("lang", "js")
            is_setup = "setup" in primary_script.attrs
            script_ir = parse_typescript_ast(
                primary_script.content,
                start_line=primary_script.start_line,
                lang=lang,
                is_script_setup=is_setup,
            )
        if split.styles:
            has_style_block = True
            first_style = split.styles[0]
            style_lang = first_style.attrs.get("lang", "css")
            is_scoped = "scoped" in first_style.attrs
            style_ir = parse_scss_ast(
                first_style.content,
                start_line=first_style.start_line,
                lang=style_lang,
                scoped=is_scoped,
            )
    elif file_type == "typescript":
        script_ir = parse_typescript_ast(source_code, start_line=1, lang="ts", is_script_setup=False)
    elif file_type == "scss":
        style_ir = parse_scss_ast(source_code, start_line=1, lang="scss", scoped=True)

    issues: list[AuditIssueSchema] = []

    # 0. Compile-level errors come first: other findings are unreliable on invalid code.
    syntax_issues = collect_syntax_issues(
        file_type=file_type,
        source_code=source_code,
        split=split if file_type == "vue_sfc" else None,
        script_language=_TS_LANGUAGE,
    )
    issues.extend(syntax_issues)

    # 1. Deterministic Template / WCAG 2.1 Checks
    if template_ir is not None:
        for elem in template_ir.elements:
            lower_tag = elem.tag.lower()
            has_click = any(ev.startswith(("@click", "v-on:click")) for ev in elem.events)
            if has_click and lower_tag in _NON_INTERACTIVE_CLICK_TAGS:
                has_role = "role" in elem.attributes or ":role" in elem.attributes
                if not elem.has_keyboard_handler or elem.tabindex is None or not has_role:
                    snippet = _line_snippet(lines, elem.line)
                    issues.append(
                        AuditIssueSchema(
                            category="accessibility",
                            severity="critical",
                            rule_code="WCAG-2.1.1",
                            title=f"Non-interactive <{elem.tag}> has click handler without keyboard accessibility",
                            line_start=elem.line,
                            line_end=elem.line,
                            code_snippet=snippet,
                            suggested_fix=f'Replace <{elem.tag} @click="..."> with a semantic <button type="button" @click="..."> element.',
                            rationale=(
                                f"Screen readers announce a <{elem.tag}> as generic static content, and keyboard-only users "
                                "cannot Tab to it or trigger it with Enter/Space unless a native <button> is used (or role, "
                                "tabindex=\"0\", and keydown handlers are explicitly wired)."
                            ),
                            wcag_criterion="WCAG 2.1.1 Keyboard (Level A) / 4.1.2 Name, Role, Value (Level A)",
                        )
                    )

            if lower_tag == "img" and elem.has_alt is False:
                issues.append(
                    AuditIssueSchema(
                        category="accessibility",
                        severity="high",
                        rule_code="WCAG-1.1.1",
                        title="Image element is missing an alt attribute",
                        line_start=elem.line,
                        line_end=elem.line,
                        code_snippet=_line_snippet(lines, elem.line),
                        suggested_fix='Add a descriptive `alt="..."` attribute, or `alt=""` if the image is purely decorative.',
                        rationale=(
                            "Without an alt attribute, screen readers often read out the raw image file URL or hash, "
                            "creating a confusing experience for blind and low-vision users."
                        ),
                        wcag_criterion="WCAG 1.1.1 Non-text Content (Level A)",
                    )
                )

            if lower_tag == "button":
                has_aria_label = any(
                    a in elem.attributes for a in ("aria-label", ":aria-label", "aria-labelledby", ":aria-labelledby")
                )
                if "type" not in elem.attributes and ":type" not in elem.attributes:
                    issues.append(
                        AuditIssueSchema(
                            category="best_practice",
                            severity="low",
                            rule_code="vue-button-explicit-type",
                            title="<button> element omits explicit type attribute",
                            line_start=elem.line,
                            line_end=elem.line,
                            code_snippet=_line_snippet(lines, elem.line),
                            suggested_fix='Add `type="button"` (or `type="submit"` inside a form) to <button>.',
                            rationale=(
                                "Buttons default to `type=\"submit\"` in HTML, which can cause unintended form submissions "
                                "and page reloads when a reusable UI component is placed inside a <form>."
                            ),
                            wcag_criterion=None,
                        )
                    )
                # Check completely empty icon button if single-line self-closing
                raw_line = _line_snippet(lines, elem.line)
                if raw_line.endswith("/>") and not has_aria_label:
                    issues.append(
                        AuditIssueSchema(
                            category="accessibility",
                            severity="high",
                            rule_code="WCAG-4.1.2",
                            title="Self-closing <button /> has no accessible name",
                            line_start=elem.line,
                            line_end=elem.line,
                            code_snippet=raw_line,
                            suggested_fix='Provide visible button text or an explicit `aria-label="Action description"`.',
                            rationale=(
                                "Assistive technologies require an accessible name to announce what a button does; "
                                "an icon-only or empty button without aria-label is announced simply as 'button'."
                            ),
                            wcag_criterion="WCAG 4.1.2 Name, Role, Value (Level A)",
                        )
                    )

            if elem.has_v_for and not elem.has_key:
                issues.append(
                    AuditIssueSchema(
                        category="best_practice",
                        severity="high",
                        rule_code="vue-require-v-for-key",
                        title=f"<{elem.tag}> uses v-for without a unique :key binding",
                        line_start=elem.line,
                        line_end=elem.line,
                        code_snippet=_line_snippet(lines, elem.line),
                        suggested_fix='Bind a stable unique identifier such as `:key="item.id"` alongside `v-for`.',
                        rationale=(
                            "Vue's virtual DOM relies on `:key` to track component and element identity across list "
                            "mutations; omitting `:key` causes subtle state mismatches and focus loss."
                        ),
                        wcag_criterion=None,
                    )
                )

        for input_line in template_ir.form_inputs_without_labels:
            issues.append(
                AuditIssueSchema(
                    category="accessibility",
                    severity="high",
                    rule_code="WCAG-1.3.1",
                    title="Form control lacks an associated <label> or aria-label",
                    line_start=input_line,
                    line_end=input_line,
                    code_snippet=_line_snippet(lines, input_line),
                    suggested_fix='Associate a `<label for="field-id">` with matching `id="field-id"`, or add `aria-label`.',
                    rationale=(
                        "Placeholder text disappears as soon as a user types and is not reliably announced as a label "
                        "by screen readers; programmatic labels also enlarge the clickable hit area."
                    ),
                    wcag_criterion="WCAG 1.3.1 Info and Relationships (Level A) / 3.3.2 Labels or Instructions (Level A)",
                )
            )

    # 2. Deterministic Script / Vue 3 + TypeScript Checks
    if script_ir is not None:
        for prop in script_ir.props:
            if prop.type in ("any", "untyped", "unknown"):
                issues.append(
                    AuditIssueSchema(
                        category="best_practice",
                        severity="medium",
                        rule_code="vue-no-untyped-props",
                        title=f"Prop '{prop.name}' is weakly typed ({prop.type})",
                        line_start=prop.line,
                        line_end=prop.line,
                        code_snippet=_line_snippet(lines, prop.line),
                        suggested_fix=f"Declare strict TypeScript generics via `defineProps<{{ {prop.name}: string }}>()`.",
                        rationale=(
                            "Using `any` or untyped array props disables compile-time prop checking in parent templates "
                            "and hides runtime contract mismatches until production."
                        ),
                        wcag_criterion=None,
                    )
                )

        for any_line in script_ir.any_type_lines:
            # Avoid duplicating a prop line already flagged above
            if any(p.line == any_line and p.type == "any" for p in script_ir.props):
                continue
            issues.append(
                AuditIssueSchema(
                    category="best_practice",
                    severity="medium",
                    rule_code="ts-no-explicit-any",
                    title="Explicit `any` type bypasses TypeScript type safety",
                    line_start=any_line,
                    line_end=any_line,
                    code_snippet=_line_snippet(lines, any_line),
                    suggested_fix="Replace `any` with a concrete interface, union type, generic parameter, or `unknown`.",
                    rationale=(
                        "`any` silently disables type checking for every downstream assignment and property access, "
                        "allowing `undefined` runtime crashes to slip past `vue-tsc`."
                    ),
                    wcag_criterion=None,
                )
            )

        if script_ir.emits and not script_ir.has_typed_emits and script_ir.lang == "ts":
            issues.append(
                AuditIssueSchema(
                    category="best_practice",
                    severity="low",
                    rule_code="vue-typed-emits",
                    title="Component emits are declared with runtime strings instead of TypeScript payloads",
                    line_start=script_ir.start_line,
                    line_end=script_ir.start_line,
                    code_snippet=f"emits: {script_ir.emits}",
                    suggested_fix="Use typed `defineEmits<{ eventName: [payload: PayloadType] }>()` syntax.",
                    rationale=(
                        "Typed `defineEmits` documents expected event arguments and ensures parent `@eventName` listeners "
                        "receive accurate autocomplete and type validation."
                    ),
                    wcag_criterion=None,
                )
            )

        for react_issue in script_ir.potential_reactivity_issues:
            parts = react_issue.rsplit("_line_", 1)
            line_num = int(parts[1]) if len(parts) == 2 and parts[1].isdigit() else script_ir.start_line
            if react_issue.startswith("destructured_reactive"):
                issues.append(
                    AuditIssueSchema(
                        category="best_practice",
                        severity="high",
                        rule_code="vue-no-reactive-destructure",
                        title="Destructuring `reactive()` directly breaks Vue reactivity tracking",
                        line_start=line_num,
                        line_end=line_num,
                        code_snippet=_line_snippet(lines, line_num),
                        suggested_fix="Wrap the reactive object with `toRefs(state)` before destructuring, or use individual `ref()` values.",
                        rationale=(
                            "Plain JavaScript destructuring copies primitive values at setup time, severing Vue's Proxy "
                            "connection so UI bindings stop updating when state changes."
                        ),
                        wcag_criterion=None,
                    )
                )
            elif react_issue.startswith("destructured_props"):
                issues.append(
                    AuditIssueSchema(
                        category="best_practice",
                        severity="medium",
                        rule_code="vue-props-reactivity-awareness",
                        title="Destructured `defineProps()` used directly — verify reactive watch/composable usage",
                        line_start=line_num,
                        line_end=line_num,
                        code_snippet=_line_snippet(lines, line_num),
                        suggested_fix="Keep `const props = defineProps<...>()` (or wrap with `toRefs(props)` / getter `() => prop` when passing to `watch` or composables).",
                        rationale=(
                            "Passing a destructured prop variable directly into `watch(label, ...)` or an external composable "
                            "passes a static snapshot rather than a reactive source."
                        ),
                        wcag_criterion=None,
                    )
                )

    # 3. Deterministic Style / Contrast & Scoped Checks
    if style_ir is not None:
        if file_type == "vue_sfc" and has_style_block and not style_ir.scoped:
            issues.append(
                AuditIssueSchema(
                    category="style",
                    severity="medium",
                    rule_code="vue-require-scoped-style",
                    title="Component <style> block is unscoped and may leak global CSS rules",
                    line_start=max(1, style_ir.start_line - 1),
                    line_end=max(1, style_ir.start_line - 1),
                    code_snippet=_line_snippet(lines, max(1, style_ir.start_line - 1)),
                    suggested_fix='Add the `scoped` attribute (`<style scoped lang="scss">`) or CSS Modules.',
                    rationale=(
                        "Unscoped styles in a component library bleed into sibling and child components across the "
                        "entire application, causing fragile specificity wars."
                    ),
                    wcag_criterion=None,
                )
            )

        min_ratio = 7.0 if wcag_level == "AAA" else 4.5
        criterion_label = (
            "WCAG 1.4.6 Contrast (Enhanced) (Level AAA)"
            if wcag_level == "AAA"
            else "WCAG 1.4.3 Contrast (Minimum) (Level AA)"
        )
        for decl in style_ir.color_declarations:
            if decl.contrast_ratio is not None and decl.contrast_ratio < min_ratio:
                severity = "critical" if decl.contrast_ratio < 3.0 else "high"
                issues.append(
                    AuditIssueSchema(
                        category="accessibility",
                        severity=severity,
                        rule_code="WCAG-1.4.3" if wcag_level != "AAA" else "WCAG-1.4.6",
                        title=(
                            f"Insufficient color contrast ({decl.contrast_ratio}:1 < {min_ratio}:1) "
                            f"on '{decl.selector}'"
                        ),
                        line_start=decl.line,
                        line_end=decl.line,
                        code_snippet=f"{decl.selector} {{ color: {decl.color}; background: {decl.background}; }}",
                        suggested_fix=(
                            f"Darken text color `{decl.color}` or adjust background `{decl.background}` so contrast "
                            f"reaches at least {min_ratio}:1 (e.g., `#374151` or `#1f2937` on `#ffffff`)."
                        ),
                        rationale=(
                            f"Computed deterministic luminance contrast between `{decl.color}` and `{decl.background}` "
                            f"is {decl.contrast_ratio}:1, which makes text difficult to read for users with low vision, "
                            "color deficiencies, or high-glare screens."
                        ),
                        wcag_criterion=criterion_label,
                    )
                )

        for outline_line in style_ir.outline_none_lines:
            issues.append(
                AuditIssueSchema(
                    category="accessibility",
                    severity="high",
                    rule_code="WCAG-2.4.7",
                    title="Focus outline suppressed (`outline: none`) without guaranteed visible replacement",
                    line_start=outline_line,
                    line_end=outline_line,
                    code_snippet=_line_snippet(lines, outline_line),
                    suggested_fix="Use `:focus-visible` with a high-contrast custom ring (e.g., `outline: 2px solid #2563eb; outline-offset: 2px;`).",
                    rationale=(
                        "Removing the browser's focus indicator leaves keyboard users unable to see which interactive "
                        "element currently has focus as they Tab through the page."
                    ),
                    wcag_criterion="WCAG 2.4.7 Focus Visible (Level AA)",
                )
            )

    return ComponentIR(
        component_name=component_name,
        file_type=file_type,
        total_lines=total_lines,
        template_ir=template_ir,
        script_ir=script_ir,
        style_ir=style_ir,
        deterministic_issues=issues,
    )

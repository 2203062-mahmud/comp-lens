"""Compile-level checks that run before any accessibility or best-practice analysis.

A component with syntax errors cannot be trusted by the other checks, so these
findings are reported first and marked critical.
"""

import re

import tree_sitter

from app.parsers.sfc_splitter import SplitSFC
from app.schemas.audit import AuditIssueSchema

# Quoted attribute values may contain ">" (v-if="a > b"), so they are consumed as a unit.
_TAG_RE = re.compile(r"""<(/?)([A-Za-z][\w.-]*)(?:"[^"]*"|'[^']*'|[^<>"'/]|/(?!>))*(/?)>""")
# Comments and {{ }} expressions can contain "<", which must not be read as a tag.
_COMMENT_RE = re.compile(r"<!--.*?-->|\{\{.*?\}\}", re.DOTALL)
_STYLE_NOISE_RE = re.compile(r""""(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|/\*.*?\*/|(?<!:)//[^\n]*""", re.DOTALL)
_KNOWN_HTML_TAGS = {
    "a", "abbr", "address", "area", "article", "aside", "audio", "b", "base", "bdi", "bdo",
    "blockquote", "body", "br", "button", "canvas", "caption", "cite", "code", "col", "colgroup",
    "data", "datalist", "dd", "del", "details", "dfn", "dialog", "div", "dl", "dt", "em", "embed",
    "fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "head",
    "header", "hgroup", "hr", "html", "i", "iframe", "img", "input", "ins", "kbd", "label", "legend",
    "li", "link", "main", "map", "mark", "menu", "meta", "meter", "nav", "noscript", "object", "ol",
    "optgroup", "option", "output", "p", "param", "picture", "pre", "progress", "q", "rp", "rt",
    "ruby", "s", "samp", "script", "search", "section", "select", "slot", "small", "source", "span",
    "strong", "style", "sub", "summary", "sup", "table", "tbody", "td", "template", "textarea",
    "tfoot", "th", "thead", "time", "title", "tr", "track", "u", "ul", "var", "video", "wbr",
    "svg", "path", "circle", "rect", "line", "polyline", "polygon", "g", "text", "defs", "use",
    "ellipse", "stop", "mask", "symbol", "pattern", "marker", "image", "tspan", "desc", "filter",
    "animate", "set", "view", "switch", "metadata",
}
_VOID_TAGS = {
    "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta",
    "param", "source", "track", "wbr",
}


def _blank(match: re.Match[str]) -> str:
    """Replace a match with spaces while keeping its line breaks, so line numbers stay exact."""
    return re.sub(r"[^\n]", " ", match.group(0))


def _syntax_issue(line: int, title: str, detail: str, fix: str) -> AuditIssueSchema:
    return AuditIssueSchema(
        category="compilation_error",
        severity="critical",
        rule_code="SYNTAX-ERROR",
        title=title,
        line_start=line,
        line_end=line,
        suggested_fix=fix,
        rationale=(
            f"{detail} The code will not compile as written. Fix this first: other findings "
            "in this report may be unreliable until the file is valid."
        ),
    )


def check_unknown_tags(template_code: str, start_line: int) -> list[AuditIssueSchema]:
    """Flag lowercase tags that are neither HTML elements nor custom elements (likely typos)."""
    issues: list[AuditIssueSchema] = []
    masked = _COMMENT_RE.sub(_blank, template_code)
    seen: set[str] = set()
    for match in _TAG_RE.finditer(masked):
        if match.group(1):
            continue
        name = match.group(2)
        # Components (PascalCase), custom elements (contain '-') and dotted names are valid.
        if name != name.lower() or "-" in name or "." in name or name.lower() in _KNOWN_HTML_TAGS:
            continue
        if name in seen:
            continue
        seen.add(name)
        line = start_line + masked.count("\n", 0, match.start())
        issues.append(
            AuditIssueSchema(
                category="best_practice",
                severity="high",
                rule_code="UNKNOWN-ELEMENT",
                title=f"Unknown element <{name}>",
                line_start=line,
                line_end=line,
                suggested_fix=f"Check the tag name. If <{name}> was meant to be a real element, correct it (for example <div>).",
                rationale=(
                    f"<{name}> is not a standard HTML element, so the browser treats it as an unknown element "
                    "and it will not render or behave as intended. This is usually a typo, such as an edit "
                    "that removed a letter from a tag name."
                ),
            )
        )
    return issues


def check_template_tags(template_code: str, start_line: int) -> list[AuditIssueSchema]:
    """Find closing tags that do not match an open tag, and tags that are never closed."""
    issues: list[AuditIssueSchema] = []
    stack: list[tuple[str, int]] = []
    masked = _COMMENT_RE.sub(_blank, template_code)

    for match in _TAG_RE.finditer(masked):
        is_close, name, self_closing = match.group(1), match.group(2), match.group(3)
        lower = name.lower()
        line = start_line + masked.count("\n", 0, match.start())
        if not is_close:
            if self_closing or lower in _VOID_TAGS:
                continue
            stack.append((lower, line))
            continue

        if stack and stack[-1][0] == lower:
            stack.pop()
            continue

        open_names = [n for n, _ in stack]
        if lower in open_names:
            # Some tags above it are still open: report the innermost one that was never closed.
            name_open, line_open = stack[-1]
            issues.append(
                _syntax_issue(
                    line_open,
                    f"Unclosed <{name_open}> tag",
                    f"<{name_open}> on line {line_open} is closed by </{name}> on line {line} "
                    "before its own closing tag.",
                    f"Add </{name_open}> before </{name}>.",
                )
            )
            while stack and stack[-1][0] != lower:
                stack.pop()
            if stack:
                stack.pop()
        elif stack:
            # The innermost open tag and this closing tag disagree: usually one of them was edited.
            name_open, line_open = stack.pop()
            issues.append(
                _syntax_issue(
                    line_open,
                    f"Tag mismatch: <{name_open}> closed by </{name}>",
                    f"<{name_open}> on line {line_open} is closed by </{name}> on line {line}. "
                    "The two tag names must match.",
                    f"Make the opening and closing tags the same name (<{name}> ... </{name}>).",
                )
            )
        else:
            issues.append(
                _syntax_issue(
                    line,
                    f"Closing tag </{name}> has no matching opening tag",
                    f"</{name}> on line {line} does not match any open tag. This is often a typo "
                    "in the tag name.",
                    f"Correct the tag name, or remove </{name}> if it is not needed.",
                )
            )

    for name_open, line_open in stack:
        issues.append(
            _syntax_issue(
                line_open,
                f"Unclosed <{name_open}> tag",
                f"<{name_open}> on line {line_open} is never closed.",
                f"Add </{name_open}> at the end of this element.",
            )
        )
    return issues


def _tree_error_lines(language: tree_sitter.Language, code: str, start_line: int) -> list[int]:
    tree = tree_sitter.Parser(language).parse(code.encode("utf-8"))
    lines: list[int] = []
    stack = [tree.root_node]
    while stack:
        node = stack.pop()
        if node.type == "ERROR" or node.is_missing:
            lines.append(start_line + node.start_point[0])
            continue
        if node.has_error:
            stack.extend(node.children)
    return sorted(set(lines))


def check_script_syntax(code: str, start_line: int, language: tree_sitter.Language) -> list[AuditIssueSchema]:
    return [
        _syntax_issue(
            line,
            "Syntax error in script",
            f"The script has invalid TypeScript/JavaScript near line {line}.",
            "Fix the syntax at this line (missing bracket, comma, quote or a mistyped keyword).",
        )
        for line in _tree_error_lines(language, code, start_line)
    ]


def check_style_braces(code: str, start_line: int) -> list[AuditIssueSchema]:
    """Style blocks use SCSS nesting, which the CSS grammar cannot parse reliably, so only check braces."""
    issues: list[AuditIssueSchema] = []
    depth = 0
    open_line = start_line
    for offset, line_text in enumerate(_STYLE_NOISE_RE.sub(_blank, code).splitlines()):
        line = start_line + offset
        for ch in line_text:
            if ch == "{":
                if depth == 0:
                    open_line = line
                depth += 1
            elif ch == "}":
                if depth == 0:
                    issues.append(
                        _syntax_issue(
                            line,
                            "Unexpected closing brace in styles",
                            f"A '}}' on line {line} has no matching '{{'.",
                            "Remove the extra brace or add the missing opening brace.",
                        )
                    )
                else:
                    depth -= 1
    if depth > 0:
        issues.append(
            _syntax_issue(
                open_line,
                "Unclosed brace in styles",
                f"The '{{' on line {open_line} is never closed.",
                "Add the missing closing brace '}'.",
            )
        )
    return issues


def collect_syntax_issues(
    file_type: str,
    source_code: str,
    split: SplitSFC | None,
    script_language: tree_sitter.Language,
) -> list[AuditIssueSchema]:
    """Return every compile-level finding for the file, in line order."""
    issues: list[AuditIssueSchema] = []
    if file_type == "vue_sfc" and split is not None:
        if split.template is not None:
            issues += check_template_tags(split.template.content, split.template.start_line)
            issues += check_unknown_tags(split.template.content, split.template.start_line)
        for block in split.scripts:
            issues += check_script_syntax(block.content, block.start_line, script_language)
        for block in split.styles:
            issues += check_style_braces(block.content, block.start_line)
    elif file_type == "typescript":
        issues += check_script_syntax(source_code, 1, script_language)
    elif file_type == "scss":
        issues += check_style_braces(source_code, 1)
    return sorted(issues, key=lambda i: i.line_start or 0)

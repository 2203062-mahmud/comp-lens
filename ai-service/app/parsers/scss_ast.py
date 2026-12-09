import re

import tree_sitter
import tree_sitter_css

from app.schemas.audit import ColorDeclaration, StyleIR

_CSS_LANGUAGE = tree_sitter.Language(tree_sitter_css.language())

_NAMED_COLORS: dict[str, tuple[int, int, int]] = {
    "black": (0, 0, 0),
    "white": (255, 255, 255),
    "red": (255, 0, 0),
    "green": (0, 128, 0),
    "blue": (0, 0, 255),
    "yellow": (255, 255, 0),
    "gray": (128, 128, 128),
    "grey": (128, 128, 128),
    "silver": (192, 192, 192),
    "lightgray": (211, 211, 211),
    "lightgrey": (211, 211, 211),
    "darkgray": (169, 169, 169),
    "darkgrey": (169, 169, 169),
    "navy": (0, 0, 128),
    "teal": (0, 128, 128),
    "orange": (255, 165, 0),
    "purple": (128, 0, 128),
}


def parse_css_color(raw: str) -> tuple[int, int, int] | None:
    """Parse hex (#rgb, #rrggbb, #rrggbbaa), rgb()/rgba(), or standard CSS named colors into (R, G, B)."""
    cleaned = re.sub(r"!important\b", "", raw, flags=re.IGNORECASE).strip().lower()
    if cleaned in _NAMED_COLORS:
        return _NAMED_COLORS[cleaned]

    hex_match = re.match(r"^#([0-9a-f]{3}|[0-9a-f]{6}|[0-9a-f]{8})$", cleaned)
    if hex_match:
        h = hex_match.group(1)
        if len(h) == 3:
            return int(h[0] * 2, 16), int(h[1] * 2, 16), int(h[2] * 2, 16)
        return int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16)

    rgb_match = re.match(
        r"^rgba?\(\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(\d{1,3})(?:\s*,\s*([0-9.]+))?\s*\)$",
        cleaned,
    )
    if rgb_match:
        alpha = float(rgb_match.group(4)) if rgb_match.group(4) is not None else 1.0
        if alpha < 0.95:
            # Semi-transparent colors depend on underlying backdrop; skip deterministic assertion
            return None
        r = min(255, int(rgb_match.group(1)))
        g = min(255, int(rgb_match.group(2)))
        b = min(255, int(rgb_match.group(3)))
        return r, g, b

    return None


def relative_luminance(rgb: tuple[int, int, int]) -> float:
    """Calculate WCAG 2.1 relative luminance for sRGB tuple (0-255)."""
    channels: list[float] = []
    for channel in rgb:
        srgb = channel / 255.0
        if srgb <= 0.03928:
            channels.append(srgb / 12.92)
        else:
            channels.append(((srgb + 0.055) / 1.055) ** 2.4)
    return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2]


def calculate_contrast_ratio(fg_raw: str, bg_raw: str) -> float | None:
    """Calculate exact WCAG 2.1 contrast ratio (L1 + 0.05) / (L2 + 0.05)."""
    fg = parse_css_color(fg_raw)
    bg = parse_css_color(bg_raw)
    if fg is None or bg is None:
        return None
    l1 = relative_luminance(fg)
    l2 = relative_luminance(bg)
    lighter, darker = (l1, l2) if l1 >= l2 else (l2, l1)
    return round((lighter + 0.05) / (darker + 0.05), 2)


def _extract_bg_color_token(raw_bg: str) -> str:
    """Extract color token from shorthand `background: #fff no-repeat` or `background-color`."""
    if parse_css_color(raw_bg) is not None:
        return raw_bg.strip()
    for token in raw_bg.split():
        if parse_css_color(token) is not None:
            return token
    return raw_bg.strip()


def parse_scss_ast(
    style_code: str,
    start_line: int = 1,
    lang: str = "scss",
    scoped: bool = False,
) -> StyleIR:
    """Parse CSS/SCSS rules with Tree-sitter and compute deterministic WCAG 2.1 contrast ratios."""
    parser = tree_sitter.Parser(_CSS_LANGUAGE)
    source_bytes = style_code.encode("utf-8")
    tree = parser.parse(source_bytes)

    selectors: list[str] = []
    color_declarations: list[ColorDeclaration] = []
    outline_none_lines: list[int] = []

    def text(node: tree_sitter.Node) -> str:
        return source_bytes[node.start_byte : node.end_byte].decode("utf-8", errors="replace")

    def walk_rule(node: tree_sitter.Node, parent_selector: str = "") -> None:
        if node.type == "rule_set":
            sel_text = ""
            block_node: tree_sitter.Node | None = None
            for child in node.children:
                if child.type == "selectors":
                    sel_text = " ".join(text(child).split())
                elif child.type == "block":
                    block_node = child

            full_selector = sel_text
            if parent_selector and sel_text:
                if "&" in sel_text:
                    full_selector = sel_text.replace("&", parent_selector)
                else:
                    full_selector = f"{parent_selector} {sel_text}"

            if full_selector and full_selector not in selectors:
                selectors.append(full_selector)

            if block_node is not None:
                fg_color: str | None = None
                bg_color: str | None = None
                fg_line: int = start_line + node.start_point.row

                for item in block_node.children:
                    if item.type == "declaration":
                        prop_name = ""
                        prop_values: list[str] = []
                        for part in item.children:
                            if part.type == "property_name":
                                prop_name = text(part).strip().lower()
                            elif part.is_named and part.type != "property_name":
                                prop_values.append(text(part).strip())
                        val_str = " ".join(prop_values).strip()
                        decl_line = start_line + item.start_point.row

                        if prop_name == "color" and val_str:
                            fg_color = val_str
                            fg_line = decl_line
                        elif prop_name in ("background-color", "background") and val_str:
                            bg_color = _extract_bg_color_token(val_str)
                        elif (
                            prop_name == "outline"
                            and val_str.lower() in ("none", "0", "0px")
                            and full_selector
                        ):
                            outline_none_lines.append(decl_line)
                    elif item.type == "rule_set":
                        walk_rule(item, full_selector)

                if fg_color and bg_color:
                    ratio = calculate_contrast_ratio(fg_color, bg_color)
                    passes_aa = (ratio >= 4.5) if ratio is not None else None
                    passes_aaa = (ratio >= 7.0) if ratio is not None else None
                    color_declarations.append(
                        ColorDeclaration(
                            selector=full_selector or "<rule>",
                            color=fg_color,
                            background=bg_color,
                            contrast_ratio=ratio,
                            passes_wcag_aa=passes_aa,
                            passes_wcag_aaa=passes_aaa,
                            line=fg_line,
                        )
                    )
            return

        for child in node.children:
            walk_rule(child, parent_selector)

    walk_rule(tree.root_node)

    return StyleIR(
        lang=lang,
        scoped=scoped,
        start_line=start_line,
        selectors=selectors,
        color_declarations=color_declarations,
        outline_none_lines=sorted(set(outline_none_lines)),
    )

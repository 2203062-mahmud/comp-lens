import tree_sitter
import tree_sitter_html

from app.schemas.audit import TemplateElement, TemplateIR

_HTML_LANGUAGE = tree_sitter.Language(tree_sitter_html.language())

_KEYBOARD_EVENT_PREFIXES = (
    "@keydown",
    "@keyup",
    "@keypress",
    "v-on:keydown",
    "v-on:keyup",
    "v-on:keypress",
)


def _extract_attributes(tag_node: tree_sitter.Node, source_bytes: bytes) -> dict[str, str]:
    attrs: dict[str, str] = {}
    for child in tag_node.children:
        if child.type == "attribute":
            name = ""
            value = ""
            for part in child.children:
                if part.type == "attribute_name":
                    name = source_bytes[part.start_byte : part.end_byte].decode("utf-8", errors="replace")
                elif part.type in ("quoted_attribute_value", "attribute_value"):
                    raw = source_bytes[part.start_byte : part.end_byte].decode("utf-8", errors="replace")
                    value = raw.strip("\"'")
            if name:
                attrs[name] = value
    return attrs


def parse_template_ast(template_code: str, start_line: int = 1) -> TemplateIR:
    """Parse Vue <template> markup into a deterministic line-mapped TemplateIR."""
    parser = tree_sitter.Parser(_HTML_LANGUAGE)
    source_bytes = template_code.encode("utf-8")
    tree = parser.parse(source_bytes)

    elements: list[TemplateElement] = []
    conditional_branches: list[str] = []
    label_for_ids: set[str] = set()
    unlabeled_form_candidates: list[tuple[int, dict[str, str], bool]] = []

    def walk(node: tree_sitter.Node, inside_label: bool = False) -> None:
        if node.type == "element":
            tag_node: tree_sitter.Node | None = None
            for child in node.children:
                if child.type in ("start_tag", "self_closing_tag"):
                    tag_node = child
                    break

            if tag_node is not None:
                tag_name = ""
                for part in tag_node.children:
                    if part.type == "tag_name":
                        tag_name = source_bytes[part.start_byte : part.end_byte].decode("utf-8", errors="replace")
                        break

                if tag_name:
                    line = start_line + tag_node.start_point.row
                    attrs = _extract_attributes(tag_node, source_bytes)

                    events: list[str] = []
                    aria_attrs: list[str] = []
                    static_or_bound_attrs: dict[str, str] = {}
                    has_keyboard = False
                    has_v_for = False
                    has_key = False
                    tabindex: str | None = None

                    for k, v in attrs.items():
                        if k.startswith(("@", "v-on:")):
                            events.append(k)
                            if k.startswith(_KEYBOARD_EVENT_PREFIXES):
                                has_keyboard = True
                        else:
                            static_or_bound_attrs[k] = v

                        clean_key = k.lstrip(":")
                        if clean_key.startswith("aria-") or clean_key == "role":
                            aria_attrs.append(k)
                        if clean_key == "tabindex":
                            tabindex = v
                        if k == "v-for":
                            has_v_for = True
                        if k in ("key", ":key", "v-bind:key"):
                            has_key = True
                        if k in ("v-if", "v-else-if"):
                            conditional_branches.append(f'{k}="{v}"')
                        elif k == "v-else":
                            conditional_branches.append("v-else")

                    lower_tag = tag_name.lower()
                    has_alt: bool | None = None
                    if lower_tag == "img":
                        has_alt = any(a in attrs for a in ("alt", ":alt", "v-bind:alt"))

                    if lower_tag == "label":
                        for_id = attrs.get("for") or attrs.get(":for")
                        if for_id:
                            label_for_ids.add(for_id)

                    if lower_tag in ("input", "select", "textarea"):
                        input_type = attrs.get("type", "text").lower()
                        if input_type not in ("hidden", "submit", "button", "reset"):
                            unlabeled_form_candidates.append((line, attrs, inside_label))

                    elements.append(
                        TemplateElement(
                            tag=tag_name,
                            line=line,
                            attributes=static_or_bound_attrs,
                            events=events,
                            aria_attributes=aria_attrs,
                            has_keyboard_handler=has_keyboard,
                            tabindex=tabindex,
                            has_alt=has_alt,
                            has_v_for=has_v_for,
                            has_key=has_key,
                        )
                    )

                    next_inside_label = inside_label or (lower_tag == "label")
                    for child in node.children:
                        if child is not tag_node and child.type != "end_tag":
                            walk(child, next_inside_label)
                    return

        for child in node.children:
            walk(child, inside_label)

    walk(tree.root_node, False)

    form_inputs_without_labels: list[int] = []
    for line, attrs, inside_label in unlabeled_form_candidates:
        if inside_label:
            continue
        has_aria_label = any(
            k in attrs
            for k in ("aria-label", ":aria-label", "aria-labelledby", ":aria-labelledby", "title", ":title")
        )
        elem_id = attrs.get("id")
        if not has_aria_label and (not elem_id or elem_id not in label_for_ids):
            form_inputs_without_labels.append(line)

    return TemplateIR(
        start_line=start_line,
        elements=elements,
        conditional_branches=conditional_branches,
        form_inputs_without_labels=form_inputs_without_labels,
    )

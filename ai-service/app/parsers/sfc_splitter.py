from dataclasses import dataclass, field

import tree_sitter
import tree_sitter_html

_HTML_LANGUAGE = tree_sitter.Language(tree_sitter_html.language())


@dataclass
class SFCBlock:
    tag: str
    content: str
    start_line: int  # 1-based line number where inner content starts
    tag_line: int  # 1-based line number of opening tag
    attrs: dict[str, str] = field(default_factory=dict)


@dataclass
class SplitSFC:
    template: SFCBlock | None = None
    scripts: list[SFCBlock] = field(default_factory=list)
    styles: list[SFCBlock] = field(default_factory=list)

    @property
    def primary_script(self) -> SFCBlock | None:
        for block in self.scripts:
            if "setup" in block.attrs:
                return block
        return self.scripts[0] if self.scripts else None


def _extract_tag_info(node: tree_sitter.Node, source_bytes: bytes) -> tuple[str, dict[str, str], tree_sitter.Node | None, tree_sitter.Node | None]:
    tag_name = ""
    attrs: dict[str, str] = {}
    start_tag_node: tree_sitter.Node | None = None
    end_tag_node: tree_sitter.Node | None = None

    for child in node.children:
        if child.type in ("start_tag", "self_closing_tag"):
            start_tag_node = child
            for sub in child.children:
                if sub.type == "tag_name":
                    tag_name = source_bytes[sub.start_byte : sub.end_byte].decode("utf-8", errors="replace").lower()
                elif sub.type == "attribute":
                    attr_name = ""
                    attr_val = ""
                    for attr_part in sub.children:
                        if attr_part.type == "attribute_name":
                            attr_name = source_bytes[attr_part.start_byte : attr_part.end_byte].decode("utf-8", errors="replace")
                        elif attr_part.type in ("quoted_attribute_value", "attribute_value"):
                            raw_val = source_bytes[attr_part.start_byte : attr_part.end_byte].decode("utf-8", errors="replace")
                            attr_val = raw_val.strip("\"'")
                    if attr_name:
                        attrs[attr_name] = attr_val
        elif child.type == "end_tag":
            end_tag_node = child

    return tag_name, attrs, start_tag_node, end_tag_node


def split_vue_sfc(source_code: str) -> SplitSFC:
    """Split a Vue 3 Single File Component into template, script, and style blocks with exact 1-based line offsets."""
    parser = tree_sitter.Parser(_HTML_LANGUAGE)
    source_bytes = source_code.encode("utf-8")
    tree = parser.parse(source_bytes)

    result = SplitSFC()

    for child in tree.root_node.children:
        if child.type not in ("element", "script_element", "style_element"):
            continue

        tag_name, attrs, start_tag_node, end_tag_node = _extract_tag_info(child, source_bytes)
        if not start_tag_node:
            continue

        if child.type == "script_element":
            tag_name = "script"
        elif child.type == "style_element":
            tag_name = "style"

        if tag_name not in ("template", "script", "style"):
            continue

        content_start_byte = start_tag_node.end_byte
        content_end_byte = end_tag_node.start_byte if end_tag_node else child.end_byte
        inner_bytes = source_bytes[content_start_byte:content_end_byte]
        inner_text = inner_bytes.decode("utf-8", errors="replace")

        # 1-based line where inner content begins
        start_line = start_tag_node.end_point.row + 1
        tag_line = start_tag_node.start_point.row + 1

        block = SFCBlock(
            tag=tag_name,
            content=inner_text,
            start_line=start_line,
            tag_line=tag_line,
            attrs=attrs,
        )

        if tag_name == "template" and result.template is None:
            result.template = block
        elif tag_name == "script":
            result.scripts.append(block)
        elif tag_name == "style":
            result.styles.append(block)

    return result

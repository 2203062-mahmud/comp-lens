import re

import tree_sitter
import tree_sitter_typescript

from app.schemas.audit import PropSymbol, ScriptIR

_TS_LANGUAGE = tree_sitter.Language(tree_sitter_typescript.language_typescript())

_REACTIVE_PRIMITIVES = {
    "ref",
    "shallowRef",
    "reactive",
    "shallowReactive",
    "computed",
    "watch",
    "watchEffect",
    "toRef",
    "toRefs",
}


def _node_text(node: tree_sitter.Node, source_bytes: bytes) -> str:
    return source_bytes[node.start_byte : node.end_byte].decode("utf-8", errors="replace")


def _extract_type_members(type_node: tree_sitter.Node, source_bytes: bytes, start_line: int) -> list[PropSymbol]:
    props: list[PropSymbol] = []
    for child in type_node.children:
        if child.type == "property_signature":
            prop_name = ""
            prop_type = "any"
            optional = False
            for part in child.children:
                if part.type in ("property_identifier", "string"):
                    prop_name = _node_text(part, source_bytes).strip("\"'")
                elif part.type == "?":
                    optional = True
                elif part.type == "type_annotation":
                    raw_type = _node_text(part, source_bytes).lstrip(":").strip()
                    prop_type = raw_type or "any"
            if prop_name:
                props.append(
                    PropSymbol(
                        name=prop_name,
                        type=prop_type,
                        required=not optional,
                        line=start_line + child.start_point.row,
                    )
                )
    return props


def _extract_runtime_props(arg_node: tree_sitter.Node, source_bytes: bytes, start_line: int) -> list[PropSymbol]:
    props: list[PropSymbol] = []
    if arg_node.type == "array":
        for child in arg_node.children:
            if child.type == "string":
                name = _node_text(child, source_bytes).strip("\"'")
                if name:
                    props.append(
                        PropSymbol(
                            name=name,
                            type="untyped",
                            required=False,
                            line=start_line + child.start_point.row,
                        )
                    )
    elif arg_node.type == "object":
        for child in arg_node.children:
            if child.type == "pair":
                key_node = child.child_by_field_name("key")
                val_node = child.child_by_field_name("value")
                if not key_node or not val_node:
                    continue
                name = _node_text(key_node, source_bytes).strip("\"'")
                line = start_line + child.start_point.row
                val_text = _node_text(val_node, source_bytes).strip()
                if val_node.type == "object":
                    prop_type = "unknown"
                    required = False
                    has_default = False
                    for prop_pair in val_node.children:
                        if prop_pair.type == "pair":
                            pk = prop_pair.child_by_field_name("key")
                            pv = prop_pair.child_by_field_name("value")
                            if pk and pv:
                                k_txt = _node_text(pk, source_bytes).strip("\"'")
                                v_txt = _node_text(pv, source_bytes).strip()
                                if k_txt == "type":
                                    prop_type = v_txt
                                elif k_txt == "required":
                                    required = v_txt == "true"
                                elif k_txt == "default":
                                    has_default = True
                    props.append(
                        PropSymbol(
                            name=name,
                            type=prop_type,
                            required=required,
                            has_default=has_default,
                            line=line,
                        )
                    )
                else:
                    props.append(
                        PropSymbol(
                            name=name,
                            type=val_text or "unknown",
                            required=False,
                            line=line,
                        )
                    )
    return props


def _extract_emits_from_call(call_node: tree_sitter.Node, source_bytes: bytes) -> tuple[list[str], bool]:
    emits: list[str] = []
    has_typed_emits = False

    type_args = call_node.child_by_field_name("type_arguments")
    if type_args is not None:
        has_typed_emits = True
        raw_type_args = _node_text(type_args, source_bytes)
        # Support both Vue 3.3+ shorthand `{ submit: [id: string] }` and call signatures `(e: 'submit', ...): void`
        for match in re.finditer(r"""\(\s*\w+\s*:\s*['"]([^'"]+)['"]""", raw_type_args):
            if match.group(1) not in emits:
                emits.append(match.group(1))
        for child in type_args.children:
            if child.type == "object_type":
                for sub in child.children:
                    if sub.type == "property_signature":
                        for p in sub.children:
                            if p.type in ("property_identifier", "string"):
                                name = _node_text(p, source_bytes).strip("\"'")
                                if name and name not in emits:
                                    emits.append(name)

    args = call_node.child_by_field_name("arguments")
    if args is not None:
        for child in args.children:
            if child.type == "array":
                for elem in child.children:
                    if elem.type == "string":
                        name = _node_text(elem, source_bytes).strip("\"'")
                        if name and name not in emits:
                            emits.append(name)
            elif child.type == "object":
                has_typed_emits = True
                for elem in child.children:
                    if elem.type == "pair":
                        k = elem.child_by_field_name("key")
                        if k:
                            name = _node_text(k, source_bytes).strip("\"'")
                            if name and name not in emits:
                                emits.append(name)

    return emits, has_typed_emits


def parse_typescript_ast(
    script_code: str,
    start_line: int = 1,
    lang: str = "ts",
    is_script_setup: bool = True,
) -> ScriptIR:
    """Parse TypeScript / Vue <script setup> code into a structured ScriptIR."""
    parser = tree_sitter.Parser(_TS_LANGUAGE)
    source_bytes = script_code.encode("utf-8")
    tree = parser.parse(source_bytes)

    interfaces: dict[str, tree_sitter.Node] = {}
    props: list[PropSymbol] = []
    default_keys: set[str] = set()
    emits: list[str] = []
    has_typed_emits = False
    reactive_primitives_found: list[str] = []
    any_type_lines: list[int] = []
    potential_reactivity_issues: list[str] = []
    uses_to_refs = False

    # First pass: collect local interfaces/type aliases so `defineProps<Props>()` resolves accurately
    for child in tree.root_node.children:
        if child.type == "interface_declaration":
            name_node = child.child_by_field_name("name")
            body_node = child.child_by_field_name("body")
            if name_node and body_node:
                interfaces[_node_text(name_node, source_bytes)] = body_node
        elif child.type == "type_alias_declaration":
            name_node = child.child_by_field_name("name")
            value_node = child.child_by_field_name("value")
            if name_node and value_node and value_node.type == "object_type":
                interfaces[_node_text(name_node, source_bytes)] = value_node

    def walk(node: tree_sitter.Node) -> None:
        nonlocal has_typed_emits, uses_to_refs

        if node.type == "predefined_type" and _node_text(node, source_bytes) == "any":
            line = start_line + node.start_point.row
            if line not in any_type_lines:
                any_type_lines.append(line)

        if node.type == "variable_declarator":
            name_node = node.child_by_field_name("name")
            val_node = node.child_by_field_name("value")
            if name_node and val_node and name_node.type == "object_pattern":
                val_text = _node_text(val_node, source_bytes)
                line = start_line + node.start_point.row
                if "defineProps" in val_text:
                    potential_reactivity_issues.append(f"destructured_props_at_line_{line}")
                elif re.match(r"^\s*reactive\s*\(", val_text):
                    potential_reactivity_issues.append(f"destructured_reactive_at_line_{line}")

        if node.type == "call_expression":
            fn_node = node.child_by_field_name("function")
            fn_name = _node_text(fn_node, source_bytes) if fn_node else ""

            if fn_name in _REACTIVE_PRIMITIVES:
                if fn_name not in reactive_primitives_found:
                    reactive_primitives_found.append(fn_name)
                if fn_name in ("toRef", "toRefs"):
                    uses_to_refs = True

            if fn_name == "withDefaults":
                args = node.child_by_field_name("arguments")
                if args:
                    named_children = [c for c in args.children if c.is_named]
                    if len(named_children) >= 2 and named_children[1].type == "object":
                        for pair in named_children[1].children:
                            if pair.type == "pair":
                                k = pair.child_by_field_name("key")
                                if k:
                                    default_keys.add(_node_text(k, source_bytes).strip("\"'"))

            if fn_name == "defineProps":
                type_args = node.child_by_field_name("type_arguments")
                if type_args is not None:
                    for child in type_args.children:
                        if child.type == "object_type":
                            props.extend(_extract_type_members(child, source_bytes, start_line))
                        elif child.type == "type_identifier":
                            ref_name = _node_text(child, source_bytes)
                            if ref_name in interfaces:
                                props.extend(_extract_type_members(interfaces[ref_name], source_bytes, start_line))
                else:
                    args = node.child_by_field_name("arguments")
                    if args is not None:
                        for child in args.children:
                            if child.type in ("array", "object"):
                                props.extend(_extract_runtime_props(child, source_bytes, start_line))

            if fn_name == "defineEmits":
                call_emits, typed = _extract_emits_from_call(node, source_bytes)
                for e in call_emits:
                    if e not in emits:
                        emits.append(e)
                if typed:
                    has_typed_emits = True

        for child in node.children:
            walk(child)

    walk(tree.root_node)

    for prop in props:
        if prop.name in default_keys:
            prop.has_default = True

    if uses_to_refs:
        potential_reactivity_issues = [
            issue for issue in potential_reactivity_issues if not issue.startswith("destructured_reactive")
        ]

    return ScriptIR(
        lang=lang,
        is_script_setup=is_script_setup,
        start_line=start_line,
        props=props,
        emits=emits,
        has_typed_emits=has_typed_emits,
        reactive_primitives=reactive_primitives_found,
        any_type_lines=sorted(any_type_lines),
        potential_reactivity_issues=potential_reactivity_issues,
    )

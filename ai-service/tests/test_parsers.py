from app.parsers.ir_builder import build_component_ir
from app.parsers.scss_ast import calculate_contrast_ratio, parse_scss_ast
from app.parsers.sfc_splitter import split_vue_sfc
from app.parsers.template_ast import parse_template_ast
from app.parsers.ts_ast import parse_typescript_ast

SAMPLE_DEFECTIVE_VUE = """<template>
  <div class="card">
    <template v-if="isVisible">
      <div class="submit-btn" @click="handleSubmit">Submit</div>
      <img :src="avatarUrl" />
      <input type="text" placeholder="Enter email" />
      <ul>
        <li v-for="item in items">{{ item }}</li>
      </ul>
    </template>
    <p v-else>Hidden</p>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'

const { title } = defineProps<{
  title: any
  items: string[]
  isVisible?: boolean
}>()

const emit = defineEmits(['submit', 'cancel'])
const { count } = reactive({ count: 0 })
const avatarUrl = ref('/user.png')

function handleSubmit(payload: any) {
  emit('submit', payload)
}
</script>

<style lang="scss">
.submit-btn {
  color: #9e9e9e;
  background-color: #ffffff;
  &:focus {
    outline: none;
  }
}
</style>
"""


def test_sfc_splitter_preserves_nested_template_and_line_offsets() -> None:
    split = split_vue_sfc(SAMPLE_DEFECTIVE_VUE)
    assert split.template is not None
    assert split.template.tag_line == 1
    assert "<div class=\"submit-btn\"" in split.template.content

    script = split.primary_script
    assert script is not None
    assert "setup" in script.attrs
    assert script.attrs.get("lang") == "ts"
    assert script.tag_line == 15

    assert len(split.styles) == 1
    assert split.styles[0].attrs.get("lang") == "scss"
    assert "scoped" not in split.styles[0].attrs


def test_contrast_ratio_math() -> None:
    assert calculate_contrast_ratio("#000000", "#ffffff") == 21.0
    low_ratio = calculate_contrast_ratio("#9e9e9e", "#ffffff")
    assert low_ratio is not None
    assert 2.6 <= low_ratio <= 2.75
    high_ratio = calculate_contrast_ratio("#1f2937", "#ffffff")
    assert high_ratio is not None
    assert high_ratio > 12.0


def test_template_ts_scss_extractors() -> None:
    split = split_vue_sfc(SAMPLE_DEFECTIVE_VUE)
    assert split.template and split.primary_script and split.styles

    tpl = parse_template_ast(split.template.content, start_line=split.template.start_line)
    div_click = next(e for e in tpl.elements if e.attributes.get("class") == "submit-btn")
    assert div_click.line == 4
    assert "@click" in div_click.events
    assert div_click.has_keyboard_handler is False

    img_el = next(e for e in tpl.elements if e.tag == "img")
    assert img_el.line == 5
    assert img_el.has_alt is False
    assert 6 in tpl.form_inputs_without_labels

    ts = parse_typescript_ast(
        split.primary_script.content,
        start_line=split.primary_script.start_line,
        lang="ts",
        is_script_setup=True,
    )
    prop_names = {p.name: p for p in ts.props}
    assert "title" in prop_names
    assert prop_names["title"].type == "any"
    assert prop_names["isVisible"].required is False
    assert ts.emits == ["submit", "cancel"]
    assert any("destructured_reactive" in r for r in ts.potential_reactivity_issues)

    style = parse_scss_ast(
        split.styles[0].content,
        start_line=split.styles[0].start_line,
        lang="scss",
        scoped=False,
    )
    assert len(style.color_declarations) == 1
    assert style.color_declarations[0].passes_wcag_aa is False
    assert len(style.outline_none_lines) == 1


def test_ir_builder_emits_grounded_deterministic_findings() -> None:
    ir = build_component_ir("UserCard.vue", "vue_sfc", SAMPLE_DEFECTIVE_VUE)
    rule_codes = {issue.rule_code for issue in ir.deterministic_issues}

    assert "WCAG-2.1.1" in rule_codes
    assert "WCAG-1.1.1" in rule_codes
    assert "WCAG-1.3.1" in rule_codes
    assert "WCAG-1.4.3" in rule_codes
    assert "WCAG-2.4.7" in rule_codes
    assert "vue-require-v-for-key" in rule_codes
    assert "vue-no-untyped-props" in rule_codes
    assert "vue-no-reactive-destructure" in rule_codes
    assert "vue-require-scoped-style" in rule_codes

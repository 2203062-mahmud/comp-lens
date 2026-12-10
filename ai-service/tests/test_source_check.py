import pytest

from app.parsers.source_check import check_source


@pytest.mark.parametrize(
    ("source", "expected"),
    [
        ('<template>\n  <div v-if="a > 1">{{ a<b }}</div>\n</template>\n', "vue_sfc"),
        ("export const add = (a: number, b: number): number => a + b\n", "typescript"),
        ('$gap: 4px;\n.a {\n  content: "{";\n  margin: $gap; // }\n}\n', "scss"),
        (".a { color: red; }\n", "scss"),
    ],
)
def test_valid_pasted_code_is_detected_without_a_filename(source: str, expected: str) -> None:
    result = check_source("", source)
    assert (result.file_type, result.valid, result.issues) == (expected, True, [])


@pytest.mark.parametrize(
    ("source", "line"),
    [
        ("<template>\n  <di>hi</div>\n</template>\n", 2),
        ("<template>\n  <p>hi</p>\n", 1),
        ("const a = {\n  b: 1\n", 1),
        ("just some words here", 1),
    ],
)
def test_broken_or_unknown_code_is_flagged_with_a_line(source: str, line: int) -> None:
    result = check_source("", source)
    assert not result.valid
    assert line in [issue.line_start for issue in result.issues]

import pytest
from fastapi.testclient import TestClient
from pydantic_ai.models.test import TestModel

from app.llm.pipeline import run_analysis_pipeline
from app.llm.provider import normalize_ollama_url
from app.main import app
from app.schemas.audit import AnalyzeRequest, LLMRuntimeConfig, RuleProfilePayload
from tests.test_parsers import SAMPLE_DEFECTIVE_VUE

client = TestClient(app)


def test_internal_parse_vue_ts_and_scss() -> None:
    vue_resp = client.post(
        "/internal/parse",
        json={
            "component_name": "UserCard.vue",
            "file_type": "vue_sfc",
            "source_code": SAMPLE_DEFECTIVE_VUE,
        },
    )
    assert vue_resp.status_code == 200
    data = vue_resp.json()
    assert data["file_type"] == "vue_sfc"
    assert len(data["deterministic_issues"]) >= 7

    ts_resp = client.post(
        "/internal/parse",
        json={
            "component_name": "useCounter.ts",
            "file_type": "typescript",
            "source_code": "import { ref } from 'vue'\nexport function useCounter(init: any) { return ref(init) }\n",
        },
    )
    assert ts_resp.status_code == 200
    assert ts_resp.json()["script_ir"]["any_type_lines"] == [2]

    scss_resp = client.post(
        "/internal/parse",
        json={
            "component_name": "tokens.scss",
            "file_type": "scss",
            "source_code": ".badge { color: #aaaaaa; background: #ffffff; }\n",
        },
    )
    assert scss_resp.status_code == 200
    assert scss_resp.json()["style_ir"]["color_declarations"][0]["passes_wcag_aa"] is False


def test_internal_analyze_offline_ast_and_rule_filtering() -> None:
    resp = client.post(
        "/internal/analyze",
        json={
            "component_name": "UserCard.vue",
            "file_type": "vue_sfc",
            "source_code": SAMPLE_DEFECTIVE_VUE,
            "rule_profile": {
                "name": "Custom Profile",
                "wcag_level": "AA",
                "test_runner": "jest",
                "rules_json": {"vue-require-scoped-style": False},
            },
            "llm_config": {
                "provider_type": "offline_ast",
                "provider_name": "complens-ast",
                "base_url": "",
                "model_name": "complens-ast-engine",
            },
        },
    )
    assert resp.status_code == 200
    body = resp.json()
    assert body["test_framework"] == "jest"
    assert "@jest/globals" in body["generated_test_code"]
    assert "UserCard" in body["generated_test_code"]
    codes = {i["rule_code"] for i in body["issues"]}
    assert "vue-require-scoped-style" not in codes
    assert "WCAG-2.1.1" in codes
    assert 0 <= body["overall_score"] < 80


@pytest.mark.anyio
async def test_pydantic_ai_pipeline_with_test_model() -> None:
    req = AnalyzeRequest(
        component_name="PrimaryButton.vue",
        file_type="vue_sfc",
        source_code=SAMPLE_DEFECTIVE_VUE,
        rule_profile=RuleProfilePayload(name="Strict", wcag_level="AA", test_runner="vitest"),
        llm_config=LLMRuntimeConfig(
            provider_type="remote_api",
            provider_name="openai",
            base_url="https://api.openai.com/v1",
            model_name="gpt-4o-mini",
            api_key="sk-test",
        ),
    )
    custom_output = {
        "accessibility_score": 65,
        "best_practice_score": 70,
        "summary_markdown": "### LLM Review\nDetected accessibility and reactivity issues.",
        "issues": [
            {
                "category": "best_practice",
                "severity": "low",
                "rule_code": "vue-component-naming",
                "title": "Prefer descriptive event payload types",
                "line_start": 23,
                "line_end": 23,
                "code_snippet": "const emit = defineEmits(['submit', 'cancel'])",
                "suggested_fix": "defineEmits<{ submit: [value: string]; cancel: [] }>()",
                "rationale": "Explicit payload types prevent parent-child contract bugs.",
                "wcag_criterion": None,
            }
        ],
        "generated_test_code": "import { describe, it, expect } from 'vitest'\ndescribe('PrimaryButton', () => { it('works', () => expect(true).toBe(true)) })",
    }
    test_model = TestModel(custom_output_args=custom_output)
    res = await run_analysis_pipeline(req, custom_model=test_model)

    assert res.llm_provider_used == "openai"
    assert res.test_framework == "vitest"
    codes = {i.rule_code for i in res.issues}
    # Both deterministic AST issues and LLM issues are preserved!
    assert "WCAG-1.4.3" in codes
    assert "vue-component-naming" in codes


def test_llm_test_connection_endpoint() -> None:
    resp = client.post(
        "/internal/llm/test",
        json={
            "provider_type": "offline_ast",
            "provider_name": "complens-ast",
            "base_url": "",
            "model_name": "complens-ast-engine",
        },
    )
    assert resp.status_code == 200
    assert resp.json()["ok"] is True


def test_ollama_url_normalization_outside_docker() -> None:
    # Outside Docker, host.docker.internal and localhost map cleanly to 127.0.0.1
    assert normalize_ollama_url("http://host.docker.internal:11434/v1", with_v1=True) == "http://127.0.0.1:11434/v1"
    assert normalize_ollama_url("http://localhost:11434", with_v1=False) == "http://127.0.0.1:11434"


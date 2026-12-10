import json
from collections.abc import AsyncIterator

from fastapi import FastAPI, HTTPException
from fastapi.responses import StreamingResponse

from app.llm.pipeline import run_analysis_pipeline, run_analysis_pipeline_stream
from app.llm.provider import fetch_ollama_models, test_llm_connection
from app.parsers.ir_builder import build_component_ir
from app.parsers.source_check import check_source
from app.schemas.audit import (
    AnalyzeRequest,
    AnalyzeResponse,
    ComponentIR,
    HealthResponse,
    LLMTestConnectionRequest,
    LLMTestConnectionResponse,
    OllamaModelsRequest,
    ParseRequest,
    SourceCheckRequest,
    SourceCheckResponse,
)

app = FastAPI(title="CompLens AI & Parsing Service", version="1.1.0")


@app.get("/health", response_model=HealthResponse)
async def health() -> HealthResponse:
    tree_sitter_ready = True
    try:
        import tree_sitter  # noqa: F401
        import tree_sitter_css  # noqa: F401
        import tree_sitter_html  # noqa: F401
        import tree_sitter_typescript  # noqa: F401
    except ImportError:
        tree_sitter_ready = False

    return HealthResponse(
        status="ok",
        service="comp-lens-ai-service",
        tree_sitter_ready=tree_sitter_ready,
    )


@app.post("/internal/parse", response_model=ComponentIR)
async def internal_parse(payload: ParseRequest) -> ComponentIR:
    """Parse raw `.vue`, `.scss`, or `.ts` source into a deterministic Tree-sitter Intermediate Representation."""
    try:
        return build_component_ir(
            component_name=payload.component_name,
            file_type=payload.file_type,
            source_code=payload.source_code,
        )
    except Exception as exc:
        raise HTTPException(status_code=422, detail=f"AST parsing failed: {exc}") from exc


@app.post("/internal/check", response_model=SourceCheckResponse)
async def internal_check(payload: SourceCheckRequest) -> SourceCheckResponse:
    """Detect the language and report compile-level errors before an audit is allowed."""
    return check_source(payload.filename, payload.source_code)


@app.post("/internal/analyze", response_model=AnalyzeResponse)
async def internal_analyze(payload: AnalyzeRequest) -> AnalyzeResponse:
    """Run Tree-sitter AST extraction + LLM / Offline AST analysis pipeline."""
    try:
        return await run_analysis_pipeline(payload)
    except Exception as exc:
        raise HTTPException(status_code=502, detail=f"LLM analysis pipeline failed: {exc}") from exc


@app.post("/internal/analyze/stream")
async def internal_analyze_stream(payload: AnalyzeRequest) -> StreamingResponse:
    """Stream real-time NDJSON pipeline phases and final AnalyzeResponse."""

    async def event_generator() -> AsyncIterator[bytes]:
        try:
            async for evt in run_analysis_pipeline_stream(payload):
                yield (json.dumps(evt) + "\n").encode("utf-8")
        except Exception as exc:  # noqa: BLE001
            err_evt = {"type": "error", "detail": f"LLM analysis pipeline failed: {exc}"}
            yield (json.dumps(err_evt) + "\n").encode("utf-8")

    return StreamingResponse(event_generator(), media_type="application/x-ndjson")


@app.post("/internal/ollama/models")
async def list_ollama_models(payload: OllamaModelsRequest) -> dict[str, list[str]]:
    """Query target Ollama instance (`GET /api/tags`) to list installed local models."""
    try:
        models = await fetch_ollama_models(payload.base_url)
        return {"models": models}
    except Exception as exc:
        raise HTTPException(
            status_code=502,
            detail=f"Failed to reach Ollama at {payload.base_url}: {exc}",
        ) from exc


@app.post("/internal/llm/test", response_model=LLMTestConnectionResponse)
async def internal_test_llm(payload: LLMTestConnectionRequest) -> LLMTestConnectionResponse:
    """Test connectivity and model discovery for Remote BYOK, Local Ollama, or Offline AST engine."""
    return await test_llm_connection(payload)

import logging
import time
from pathlib import Path
from urllib.parse import urlparse, urlunparse

import httpx
from openai import AsyncOpenAI
from pydantic_ai.models.openai import OpenAIChatModel
from pydantic_ai.providers.openai import OpenAIProvider

from app.schemas.audit import LLMRuntimeConfig, LLMTestConnectionRequest, LLMTestConnectionResponse

logger = logging.getLogger("llm.diagnostics")

PROVIDER_DEFAULT_BASE_URLS: dict[str, str] = {
    "openai": "https://api.openai.com/v1",
    "gemini": "https://generativelanguage.googleapis.com/v1beta/openai",
    "deepseek": "https://api.deepseek.com/v1",
    "groq": "https://api.groq.com/openai/v1",
    "ollama": "http://127.0.0.1:11434/v1",
}


def _running_in_docker() -> bool:
    return Path("/.dockerenv").exists()


def normalize_ollama_url(raw_url: str, with_v1: bool = True) -> str:
    """Adapt Ollama host automatically between Docker (`host.docker.internal`) and native host (`127.0.0.1`)."""
    cleaned = raw_url.strip().rstrip("/") or "http://127.0.0.1:11434"
    if "://" not in cleaned:
        cleaned = f"http://{cleaned}"

    parsed = urlparse(cleaned)
    hostname = (parsed.hostname or "127.0.0.1").lower()
    port = parsed.port or 11434

    in_docker = _running_in_docker()
    if in_docker and hostname in ("localhost", "127.0.0.1"):
        target_host = "host.docker.internal"
    elif not in_docker and hostname in ("host.docker.internal", "localhost"):
        target_host = "127.0.0.1"
    else:
        target_host = hostname

    netloc = f"{target_host}:{port}" if parsed.port or port else target_host
    base_path = parsed.path.rstrip("/").removesuffix("/v1")
    final_path = f"{base_path}/v1" if with_v1 else base_path
    return urlunparse((parsed.scheme or "http", netloc, final_path, "", "", "")).rstrip("/")


def resolve_base_url(provider_type: str, provider_name: str, base_url: str) -> str:
    if provider_type == "local_ollama":
        return normalize_ollama_url(base_url, with_v1=True)

    cleaned = base_url.strip().rstrip("/")
    if cleaned:
        return cleaned
    key = provider_name.strip().lower()
    return PROVIDER_DEFAULT_BASE_URLS.get(key, "https://api.openai.com/v1")


async def _log_llm_response(response: httpx.Response) -> None:
    """Log finish_reason, token usage and status of every chat completion (diagnostics only)."""
    if "/chat/completions" not in str(response.request.url):
        return
    await response.aread()
    try:
        data = response.json()
        choice = (data.get("choices") or [{}])[0]
        usage = data.get("usage") or {}
        content = (choice.get("message") or {}).get("content") or ""
        logger.warning(
            "LLM response status=%s finish_reason=%s prompt_tokens=%s completion_tokens=%s content_chars=%d",
            response.status_code,
            choice.get("finish_reason"),
            usage.get("prompt_tokens"),
            usage.get("completion_tokens"),
            len(content),
        )
    except (ValueError, AttributeError, TypeError):
        logger.warning("LLM response status=%s body=%s", response.status_code, response.text[:500])


def build_openai_compatible_model(cfg: LLMRuntimeConfig) -> OpenAIChatModel:
    """Create a PydanticAI OpenAIChatModel targeting either Remote BYOK or Local Ollama."""
    resolved_url = resolve_base_url(cfg.provider_type, cfg.provider_name, cfg.base_url)
    api_key = (cfg.api_key or "").strip() or "ollama"

    connect_timeout = 5.0 if cfg.provider_type == "local_ollama" else 15.0
    http_client = httpx.AsyncClient(
        timeout=httpx.Timeout(160.0, connect=connect_timeout),
        event_hooks={"response": [_log_llm_response]},
    )
    openai_client = AsyncOpenAI(
        base_url=resolved_url,
        api_key=api_key,
        max_retries=1,
        http_client=http_client,
    )
    provider = OpenAIProvider(openai_client=openai_client)
    # Don't send `response_format=json_object`: Groq then rejects a reply with any JSON
    # slip as a 400, so PydanticAI never sees it and cannot retry.
    return OpenAIChatModel(
        cfg.model_name,
        provider=provider,
        profile={"supports_json_object_output": False},
    )


async def fetch_ollama_models(base_url: str) -> list[str]:
    """Query Ollama `GET /api/tags` (zero-token metadata endpoint) to discover installed local models."""
    root = normalize_ollama_url(base_url, with_v1=False)
    timeout = httpx.Timeout(6.0, connect=2.5)
    async with httpx.AsyncClient(timeout=timeout) as client:
        resp = await client.get(f"{root}/api/tags")
        resp.raise_for_status()
        data = resp.json()
        return [str(m.get("name")) for m in data.get("models", []) if m.get("name")]


def _match_ollama_model(requested: str, installed: list[str]) -> str | None:
    req = requested.strip()
    if not req:
        return installed[0] if installed else None
    if req in installed:
        return req
    if f"{req}:latest" in installed:
        return f"{req}:latest"
    base_req = req.split(":", 1)[0].lower()
    for candidate in installed:
        if candidate.lower().split(":", 1)[0] == base_req:
            return candidate
    return None


def _match_remote_model(requested: str, available_models: list[str]) -> bool:
    req = requested.strip().lower().removeprefix("models/")
    if not req or not available_models:
        return True
    normalized = {m.lower().removeprefix("models/") for m in available_models}
    if req in normalized:
        return True
    return any(m.startswith(req) or req.startswith(m) for m in normalized)


async def ensure_ollama_ready(base_url: str, requested_model: str) -> str:
    """Fail fast with a clear message if Ollama isn't running or the model isn't pulled; return resolved model tag."""
    root = normalize_ollama_url(base_url, with_v1=False)
    try:
        installed = await fetch_ollama_models(base_url)
    except (httpx.HTTPError, ValueError, OSError) as exc:
        raise RuntimeError(
            f"Local Ollama is not reachable at {root}. Please start the Ollama app (or run `ollama serve` in a terminal) and retry. ({exc})"
        ) from exc

    if not installed:
        raise RuntimeError(
            f"Connected to Ollama at {root}, but no models are installed yet. Run `ollama pull {requested_model or 'qwen2.5-coder:7b'}` first."
        )

    matched = _match_ollama_model(requested_model, installed)
    if matched:
        return matched

    raise RuntimeError(
        f"Model '{requested_model}' is not installed in Local Ollama. Installed models: {', '.join(installed)}. "
        f"Select an installed model in Settings or run `ollama pull {requested_model}`."
    )


async def test_llm_connection(req: LLMTestConnectionRequest) -> LLMTestConnectionResponse:
    """Zero-credit / zero-token health and model-availability check via `/api/tags` or `/v1/models`."""
    started = time.perf_counter()

    if req.provider_type == "offline_ast":
        return LLMTestConnectionResponse(
            ok=True,
            model_available=True,
            status="active",
            provider_type="offline_ast",
            message="Active — Built-in Tree-sitter AST & WCAG deterministic engine is ready (0 credits).",
            latency_ms=1,
            models=["complens-ast-engine"],
        )

    if req.provider_type == "local_ollama":
        root = normalize_ollama_url(req.base_url, with_v1=False)
        try:
            models = await fetch_ollama_models(req.base_url)
            elapsed = int((time.perf_counter() - started) * 1000)
            if not models:
                return LLMTestConnectionResponse(
                    ok=True,
                    model_available=False,
                    status="inactive",
                    provider_type="local_ollama",
                    message=f"Inactive — Ollama is running at {root}, but no models are pulled yet.",
                    latency_ms=elapsed,
                    models=[],
                )

            target_model = req.model_name.strip()
            matched = _match_ollama_model(target_model, models)
            if target_model and not matched:
                return LLMTestConnectionResponse(
                    ok=True,
                    model_available=False,
                    status="inactive",
                    provider_type="local_ollama",
                    message=(
                        f"Inactive — Ollama is online, but model '{target_model}' is not pulled. "
                        f"Available: {', '.join(models)}."
                    ),
                    latency_ms=elapsed,
                    models=models,
                )

            resolved_label = matched or models[0]
            return LLMTestConnectionResponse(
                ok=True,
                model_available=True,
                status="active",
                provider_type="local_ollama",
                message=f"Active — Ollama online at {root}; model '{resolved_label}' is ready.",
                latency_ms=elapsed,
                models=models,
            )
        except (httpx.HTTPError, ValueError, OSError):
            elapsed = int((time.perf_counter() - started) * 1000)
            return LLMTestConnectionResponse(
                ok=False,
                model_available=False,
                status="inactive",
                provider_type="local_ollama",
                message=f"Inactive — Local Ollama daemon is offline at {root} (run `ollama serve`).",
                latency_ms=elapsed,
                models=[],
            )

    # Remote OpenAI-compatible zero-token metadata check (`GET /models` — 0 tokens, $0.00 cost)
    resolved_url = resolve_base_url(req.provider_type, req.provider_name, req.base_url)
    api_key = (req.api_key or "").strip()
    if not api_key:
        return LLMTestConnectionResponse(
            ok=False,
            model_available=False,
            status="inactive",
            provider_type="remote_api",
            message="Inactive — No API key configured for this provider.",
            latency_ms=0,
            models=[],
        )

    try:
        headers = {"Authorization": f"Bearer {api_key}"}
        timeout = httpx.Timeout(10.0, connect=4.0)
        async with httpx.AsyncClient(timeout=timeout) as client:
            resp = await client.get(f"{resolved_url}/models", headers=headers)
            elapsed = int((time.perf_counter() - started) * 1000)
            if resp.status_code in (401, 403):
                return LLMTestConnectionResponse(
                    ok=False,
                    model_available=False,
                    status="inactive",
                    provider_type="remote_api",
                    message=f"Inactive — API key rejected by {req.provider_name} (HTTP {resp.status_code}).",
                    latency_ms=elapsed,
                    models=[],
                )
            if resp.status_code >= 400:
                return LLMTestConnectionResponse(
                    ok=False,
                    model_available=False,
                    status="inactive",
                    provider_type="remote_api",
                    message=f"Inactive — Provider returned HTTP {resp.status_code}.",
                    latency_ms=elapsed,
                    models=[],
                )

            payload = resp.json()
            raw_models = payload.get("data", []) if isinstance(payload, dict) else []
            clean_models: list[str] = []
            for m in raw_models:
                if isinstance(m, dict) and m.get("id"):
                    clean_id = str(m["id"]).removeprefix("models/")
                    if clean_id not in clean_models:
                        clean_models.append(clean_id)

            target_model = req.model_name.strip()
            has_model = _match_remote_model(target_model, clean_models)
            if target_model and clean_models and not has_model:
                return LLMTestConnectionResponse(
                    ok=True,
                    model_available=False,
                    status="inactive",
                    provider_type="remote_api",
                    message=(
                        f"Inactive — API key is valid, but model '{target_model}' was not found "
                        f"in {req.provider_name}'s available models."
                    ),
                    latency_ms=elapsed,
                    models=clean_models[:80],
                )

            return LLMTestConnectionResponse(
                ok=True,
                model_available=True,
                status="active",
                provider_type="remote_api",
                message=(
                    f"Active — Key authenticated & model '{target_model or 'default'}' verified "
                    f"via zero-credit metadata check ({elapsed} ms)."
                ),
                latency_ms=elapsed,
                models=clean_models[:80],
            )
    except (httpx.HTTPError, ValueError, OSError) as exc:
        elapsed = int((time.perf_counter() - started) * 1000)
        return LLMTestConnectionResponse(
            ok=False,
            model_available=False,
            status="inactive",
            provider_type="remote_api",
            message=f"Inactive — Could not reach {resolved_url}: {exc}",
            latency_ms=elapsed,
            models=[],
        )

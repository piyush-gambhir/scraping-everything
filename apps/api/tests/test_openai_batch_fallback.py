import asyncio
import os
import pytest

from utils.llm_providers.openai_provider import OpenAIProvider
from utils.llm_providers.base import LLMRequest


@pytest.mark.asyncio
async def test_openai_generate_batch_fallback(monkeypatch):
    # Force fallback path by disabling feature flag
    monkeypatch.setenv("USE_OPENAI_BATCH_API", "false")
    provider = OpenAIProvider(api_key="sk-test")

    # Monkeypatch generate to avoid real API call
    async def fake_generate(req: LLMRequest):
        from utils.llm_providers.base import LLMResponse

        return LLMResponse(
            content="ok",
            tokens_used=1,
            cost_estimate=0.0,
            provider="openai",
            model=req.model or provider.default_model,
            processing_time=0.0,
            success=True,
        )

    provider.generate = fake_generate  # type: ignore

    reqs = [LLMRequest(prompt="hello", max_tokens=5)]
    res = await provider.generate_batch(reqs)
    assert len(res) == 1
    assert res[0].success

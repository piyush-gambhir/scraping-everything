"""Response mapping for providers that call the official LLM SDKs.

The SDK clients are replaced with fakes that return real SDK types, so these
tests cover our field mapping without network access.
"""

from types import SimpleNamespace
from unittest.mock import AsyncMock

import pytest
from google.genai import types as gtypes
from together.types import ChatCompletion

from app.config import settings
from utils.llm_providers.anthropic_provider import AnthropicProvider
from utils.llm_providers.base import LLMRequest
from utils.llm_providers.google_provider import GoogleProvider
from utils.llm_providers.together_provider import TogetherProvider


@pytest.mark.asyncio
async def test_together_generate_maps_choice_and_usage():
    provider = TogetherProvider(api_key="test")
    data = {
        "id": "c1",
        "object": "chat.completion",
        "created": 0,
        "model": "m",
        "choices": [
            {
                "index": 0,
                "finish_reason": "stop",
                "message": {"role": "assistant", "content": "hi"},
            }
        ],
        "usage": {"prompt_tokens": 3, "completion_tokens": 2, "total_tokens": 5},
    }
    # construct() builds the model leniently, as the SDK does for responses.
    completion = ChatCompletion.construct(**data)
    create = AsyncMock(return_value=completion)
    provider.client = SimpleNamespace(
        chat=SimpleNamespace(completions=SimpleNamespace(create=create))
    )

    res = await provider.generate(LLMRequest(prompt="p", json_mode=True))

    assert res.success and res.content == "hi" and res.tokens_used == 5
    kwargs = create.call_args.kwargs
    assert kwargs["response_format"] == {"type": "json_object"}
    assert "max_tokens" not in kwargs  # None values are not sent


@pytest.mark.asyncio
async def test_together_generate_error_returns_failure():
    provider = TogetherProvider(api_key="test")
    create = AsyncMock(side_effect=RuntimeError("boom"))
    provider.client = SimpleNamespace(
        chat=SimpleNamespace(completions=SimpleNamespace(create=create))
    )

    res = await provider.generate(LLMRequest(prompt="p"))

    assert not res.success and res.error_message == "boom"


@pytest.mark.asyncio
async def test_anthropic_batch_maps_results(monkeypatch):
    from anthropic.types.messages import MessageBatch, MessageBatchIndividualResponse

    monkeypatch.setattr(settings, "use_anthropic_batch_api", True)
    provider = AnthropicProvider(api_key="test")

    batch = MessageBatch.model_validate(
        {
            "id": "b1",
            "type": "message_batch",
            "processing_status": "ended",
            "created_at": "2026-01-01T00:00:00Z",
            "expires_at": "2026-01-02T00:00:00Z",
            "request_counts": {
                "processing": 0,
                "succeeded": 1,
                "errored": 1,
                "canceled": 0,
                "expired": 0,
            },
            "results_url": "https://example.invalid/results",
        }
    )
    items = [
        MessageBatchIndividualResponse.model_validate(
            {
                "custom_id": "req-0",
                "result": {
                    "type": "succeeded",
                    "message": {
                        "id": "m1",
                        "type": "message",
                        "role": "assistant",
                        "model": "claude-3-5-haiku-20241022",
                        "content": [{"type": "text", "text": "answer"}],
                        "stop_reason": "end_turn",
                        "usage": {"input_tokens": 10, "output_tokens": 4},
                    },
                },
            }
        ),
        MessageBatchIndividualResponse.model_validate(
            {
                "custom_id": "req-1",
                "result": {
                    "type": "errored",
                    "error": {
                        "type": "error",
                        "error": {"type": "api_error", "message": "x"},
                    },
                },
            }
        ),
    ]

    async def _aiter():
        for item in items:
            yield item

    batches = SimpleNamespace(
        create=AsyncMock(return_value=batch),
        retrieve=AsyncMock(return_value=batch),
        results=AsyncMock(return_value=_aiter()),
    )
    fake = SimpleNamespace(messages=SimpleNamespace(batches=batches))
    provider.client = SimpleNamespace(with_options=lambda **_: fake)
    provider.generate = AsyncMock(side_effect=AssertionError("no fallback"))

    res = await provider.generate_batch(
        [LLMRequest(prompt="a"), LLMRequest(prompt="b")]
    )

    assert [r.content for r in res] == ["answer", ""]
    assert [r.tokens_used for r in res] == [14, 0]
    assert [r.success for r in res] == [True, False]
    assert res[1].error_message == "x"


@pytest.mark.asyncio
async def test_google_generate_maps_text_and_no_text_is_failure():
    provider = GoogleProvider(api_key="test")
    ok = gtypes.GenerateContentResponse(
        candidates=[
            gtypes.Candidate(
                content=gtypes.Content(role="model", parts=[gtypes.Part(text="yo")])
            )
        ]
    )
    empty = gtypes.GenerateContentResponse(candidates=[])
    gen = AsyncMock(side_effect=[ok, empty])
    provider.client = SimpleNamespace(
        aio=SimpleNamespace(models=SimpleNamespace(generate_content=gen))
    )

    first = await provider.generate(LLMRequest(prompt="p", system_prompt="s"))
    second = await provider.generate(LLMRequest(prompt="p"))

    assert first.success and first.content == "yo"
    assert gen.call_args_list[0].kwargs["contents"] == "System: s\n\nUser: p"
    assert not second.success


@pytest.mark.asyncio
async def test_google_batch_maps_inlined_responses(monkeypatch):
    monkeypatch.setattr(settings, "use_gemini_batch_api", True)
    provider = GoogleProvider(api_key="test")
    job = gtypes.BatchJob(
        name="batches/1",
        state=gtypes.JobState.JOB_STATE_SUCCEEDED,
        dest=gtypes.BatchJobDestination(
            inlined_responses=[
                gtypes.InlinedResponse(
                    response=gtypes.GenerateContentResponse(
                        candidates=[
                            gtypes.Candidate(
                                content=gtypes.Content(
                                    role="model", parts=[gtypes.Part(text="out")]
                                )
                            )
                        ]
                    )
                ),
                gtypes.InlinedResponse(error=gtypes.JobError(message="bad")),
            ]
        ),
    )
    batches = SimpleNamespace(
        create=AsyncMock(return_value=job), get=AsyncMock(return_value=job)
    )
    provider.batch_client = SimpleNamespace(aio=SimpleNamespace(batches=batches))
    provider.generate = AsyncMock(side_effect=AssertionError("no fallback"))

    res = await provider.generate_batch(
        [LLMRequest(prompt="a"), LLMRequest(prompt="b")]
    )

    assert [r.content for r in res] == ["out", ""]
    assert [r.success for r in res] == [True, False]
    assert res[1].error_message == "bad"


def _ok_response(text):
    return gtypes.InlinedResponse(
        response=gtypes.GenerateContentResponse(
            candidates=[
                gtypes.Candidate(
                    content=gtypes.Content(role="model", parts=[gtypes.Part(text=text)])
                )
            ]
        )
    )


@pytest.mark.asyncio
@pytest.mark.parametrize(
    "state,outputs",
    [
        (gtypes.JobState.JOB_STATE_FAILED, None),  # failed job, no dest
        (gtypes.JobState.JOB_STATE_SUCCEEDED, ["only one"]),  # short list
    ],
)
async def test_google_batch_falls_back_when_job_incomplete(monkeypatch, state, outputs):
    from utils.llm_providers.base import LLMResponse

    monkeypatch.setattr(settings, "use_gemini_batch_api", True)
    provider = GoogleProvider(api_key="test")
    dest = (
        gtypes.BatchJobDestination(inlined_responses=[_ok_response(t) for t in outputs])
        if outputs
        else None
    )
    job = gtypes.BatchJob(name="batches/1", state=state, dest=dest)
    batches = SimpleNamespace(
        create=AsyncMock(return_value=job), get=AsyncMock(return_value=job)
    )
    provider.batch_client = SimpleNamespace(aio=SimpleNamespace(batches=batches))

    async def fake_generate(req):
        return LLMResponse(
            content=f"direct {req.prompt}",
            tokens_used=0,
            cost_estimate=0.0,
            provider="google",
            model=provider.default_model,
            processing_time=0.0,
            success=True,
        )

    provider.generate = fake_generate

    res = await provider.generate_batch(
        [LLMRequest(prompt="a"), LLMRequest(prompt="b")]
    )

    assert [r.content for r in res] == ["direct a", "direct b"]

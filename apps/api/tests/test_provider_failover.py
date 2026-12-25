"""Failover between LLM providers, checked by counting provider calls."""

import asyncio
from types import SimpleNamespace

import pytest

from app.config import settings
from utils.llm_providers import provider_manager as pm
from utils.llm_providers.azure_openai_provider import AzureOpenAIProvider
from utils.llm_providers.base import LLMRequest, LLMResponse

REQUEST = LLMRequest(prompt="p", max_tokens=10)


class _Provider:
    default_model = "m"

    def __init__(self, name, cost, mode):
        self.name, self.cost, self.mode, self.calls = name, cost, mode, 0

    def get_token_count(self, text):
        return 1

    def estimate_cost(self, prompt_tokens, completion_tokens, model):
        return self.cost

    async def generate(self, request):
        self.calls += 1
        mode = self.mode.pop(0) if isinstance(self.mode, list) else self.mode
        if mode == "hang":
            await asyncio.sleep(3600)
        return LLMResponse(
            content="{}" if mode == "ok" else "",
            tokens_used=1,
            cost_estimate=0.0,
            provider=self.name,
            model="m",
            processing_time=0.001 if mode != "slow" else pm.SLOW_FAILURE_SECONDS,
            success=mode == "ok",
            error_message=None
            if mode == "ok"
            else f"{self.name} down"
            if mode in ("fail", "slow")
            else mode,
        )


@pytest.fixture
def make(monkeypatch):
    for key in ("openai", "anthropic", "google", "azure_openai", "together", "nvidia"):
        monkeypatch.setattr(settings, f"{key}_api_key", None)
    monkeypatch.setattr(settings, "llm_timeout_seconds", 0.05)

    def _make(*modes):
        """One provider per mode, cheapest first: p0, p1, ..."""
        manager = pm.ProviderManager()
        for i, mode in enumerate(modes):
            name = f"p{i}"
            manager.providers[name] = _Provider(name, i + 1, mode)
            manager.provider_health[name] = True
            manager.provider_stats[name] = {
                "requests": 0,
                "successes": 0,
                "failures": 0,
                "avg_response_time": 0.0,
                "total_cost": 0.0,
            }
        return manager

    return _make


def _calls(manager):
    return [p.calls for p in manager.providers.values()]


@pytest.mark.asyncio
async def test_success_calls_only_the_cheapest_provider(make):
    manager = make("ok", "ok", "ok")
    res = await manager.generate_with_failover(REQUEST)
    assert res.success and res.provider == "p0"
    assert _calls(manager) == [1, 0, 0]


@pytest.mark.asyncio
async def test_broken_provider_fails_over_then_rests(make):
    manager = make("fail", "ok")
    for _ in range(5):
        res = await manager.generate_with_failover(REQUEST)
        assert res.success and res.provider == "p1"
    assert _calls(manager) == [pm.REST_AFTER_FAILURES, 5]


@pytest.mark.asyncio
async def test_all_providers_down_calls_each_once(make):
    manager = make(*["fail"] * 6)
    # The second and third rounds run while every provider is resting.
    for i in range(1, 4):
        res = await manager.generate_with_failover(REQUEST)
        assert not res.success and res.error_message.endswith("down")
        assert _calls(manager) == [i] * 6


@pytest.mark.asyncio
@pytest.mark.parametrize(
    "providers, calls", [(1, [4]), (2, [2, 2]), (3, [2, 1, 1]), (4, [1] * 4)]
)
async def test_quick_failures_are_repeated_up_to_four_attempts(make, providers, calls):
    manager = make(*["fail"] * providers)
    assert not (await manager.generate_with_failover(REQUEST)).success
    assert _calls(manager) == calls


@pytest.mark.asyncio
async def test_first_error_is_returned_and_preferred_goes_first(make):
    manager = make("fail", "fail", "fail")
    res = await manager.generate_with_failover(REQUEST, preferred_provider="p2")
    assert res.error_message == "p2 down"
    assert _calls(manager) == [1, 1, 2]


@pytest.mark.asyncio
async def test_hanging_provider_hits_the_limit_and_fails_over(make):
    manager = make("hang", "ok")
    res = await manager.generate_with_failover(REQUEST)
    assert res.success and res.provider == "p1"
    assert _calls(manager) == [1, 1]
    assert manager.provider_health["p0"]  # it rests, it is not switched off


@pytest.mark.asyncio
async def test_single_provider_is_rescued_by_the_fourth_attempt(make):
    manager = make(["fail", "fail", "fail", "ok"])
    assert (await manager.generate_with_failover(REQUEST)).success


@pytest.mark.asyncio
@pytest.mark.parametrize(
    "mode",
    [
        "hang",
        "slow",
        "Error code: 401 - bad key",  # OpenAI, Together
        "403 forbidden",  # Anthropic, Google
        "Client error '400 Bad Request' for url 'x'",  # Azure, NVIDIA
    ],
)
async def test_timeouts_and_rejected_requests_are_not_repeated(make, mode):
    manager = make(mode)
    res = await manager.generate_with_failover(REQUEST)
    assert not res.success
    assert _calls(manager) == [1]


@pytest.mark.asyncio
@pytest.mark.parametrize("mode", ["Error code: 429 - limit", "Error code: 500 - 401"])
async def test_other_errors_are_repeated(make, mode):
    manager = make(mode)
    await manager.generate_with_failover(REQUEST)
    assert _calls(manager) == [4]


@pytest.mark.asyncio
async def test_rested_provider_is_tested_by_one_request_and_recovers(make, monkeypatch):
    now = 1000.0
    monkeypatch.setattr(pm, "time", SimpleNamespace(monotonic=lambda: now))
    manager = make(["fail", "fail", "hang", "ok", "ok"], "ok")
    cheapest = manager.providers["p0"]
    for _ in range(2):
        await manager.generate_with_failover(REQUEST)

    now += pm.REST_SECONDS + 1
    await asyncio.gather(*[manager.generate_with_failover(REQUEST) for _ in range(5)])
    assert cheapest.calls == 3

    now += pm.REST_SECONDS + 1
    for _ in range(2):
        res = await manager.generate_with_failover(REQUEST)
        assert res.provider == "p0"
    assert cheapest.calls == 5


def test_azure_provider_name_matches_its_manager_key():
    provider = AzureOpenAIProvider("k", "https://example.invalid", "d")
    assert provider.name == "azure_openai"

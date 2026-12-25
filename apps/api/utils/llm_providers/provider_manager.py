import asyncio
import re
import time
from itertools import chain, repeat
from typing import Collection, Dict, List, Optional, Any
from enum import Enum
import structlog

from app.config import settings
from .base import BaseLLMProvider, LLMRequest, LLMResponse
from .openai_provider import OpenAIProvider
from .anthropic_provider import AnthropicProvider
from .google_provider import GoogleProvider
from .azure_openai_provider import AzureOpenAIProvider
from .together_provider import TogetherProvider
from .nvidia_provider import NvidiaProvider

logger = structlog.get_logger()

# After this many failures in a row a provider rests, so that requests go to
# the other providers first instead of each waiting for it to fail again.
REST_AFTER_FAILURES = 2
REST_SECONDS = 60

# Attempts for one request, unless there are more providers than this.
MAX_ATTEMPTS = 4
# A failure that took this long is not repeated. It is the client timeout of the
# Together, Azure and NVIDIA providers.
SLOW_FAILURE_SECONDS = 60
# How the SDKs and httpx start the message of a 400, 401 or 403, which fails
# again however often it is sent.
PERMANENT_ERROR = re.compile(r"(Error code: |Client error ')?40[013]\b")


class ProviderStrategy(Enum):
    COST_OPTIMIZED = "cost_optimized"
    PERFORMANCE = "performance"
    BALANCED = "balanced"
    ROUND_ROBIN = "round_robin"


class ProviderManager:
    def __init__(self):
        self.providers: Dict[str, BaseLLMProvider] = {}
        self.provider_health: Dict[str, bool] = {}
        self.provider_stats: Dict[str, Dict[str, Any]] = {}
        self._failures_in_a_row: Dict[str, int] = {}
        self._rest_until: Dict[str, float] = {}
        self._initialize_providers()

    def _initialize_providers(self):
        """Initialize available LLM providers based on configuration"""
        if settings.openai_api_key:
            try:
                self.providers["openai"] = OpenAIProvider(settings.openai_api_key)
                self.provider_health["openai"] = True
                self.provider_stats["openai"] = {
                    "requests": 0,
                    "successes": 0,
                    "failures": 0,
                    "avg_response_time": 0.0,
                    "total_cost": 0.0,
                }
                logger.info("OpenAI provider initialized")
            except Exception as e:
                logger.error("Failed to initialize OpenAI provider", error=str(e))

        if settings.anthropic_api_key:
            try:
                self.providers["anthropic"] = AnthropicProvider(
                    settings.anthropic_api_key
                )
                self.provider_health["anthropic"] = True
                self.provider_stats["anthropic"] = {
                    "requests": 0,
                    "successes": 0,
                    "failures": 0,
                    "avg_response_time": 0.0,
                    "total_cost": 0.0,
                }
                logger.info("Anthropic provider initialized")
            except Exception as e:
                logger.error("Failed to initialize Anthropic provider", error=str(e))

        if settings.google_api_key:
            try:
                self.providers["google"] = GoogleProvider(settings.google_api_key)
                self.provider_health["google"] = True
                self.provider_stats["google"] = {
                    "requests": 0,
                    "successes": 0,
                    "failures": 0,
                    "avg_response_time": 0.0,
                    "total_cost": 0.0,
                }
                logger.info("Google provider initialized")
            except Exception as e:
                logger.error("Failed to initialize Google provider", error=str(e))
        if settings.azure_openai_api_key and settings.azure_openai_endpoint:
            try:
                deployment = "gpt-4o-mini"
                self.providers["azure_openai"] = AzureOpenAIProvider(
                    api_key=settings.azure_openai_api_key,
                    endpoint=settings.azure_openai_endpoint,
                    deployment=deployment,
                )
                self.provider_health["azure_openai"] = True
                self.provider_stats["azure_openai"] = {
                    "requests": 0,
                    "successes": 0,
                    "failures": 0,
                    "avg_response_time": 0.0,
                    "total_cost": 0.0,
                }
                logger.info("Azure OpenAI provider initialized")
            except Exception as e:
                logger.error("Failed to initialize Azure OpenAI provider", error=str(e))
        if settings.together_api_key:
            try:
                self.providers["together"] = TogetherProvider(settings.together_api_key)
                self.provider_health["together"] = True
                self.provider_stats["together"] = {
                    "requests": 0,
                    "successes": 0,
                    "failures": 0,
                    "avg_response_time": 0.0,
                    "total_cost": 0.0,
                }
                logger.info("Together.ai provider initialized")
            except Exception as e:
                logger.error("Failed to initialize Together.ai provider", error=str(e))
        if settings.nvidia_api_key:
            try:
                self.providers["nvidia"] = NvidiaProvider(settings.nvidia_api_key)
                self.provider_health["nvidia"] = True
                self.provider_stats["nvidia"] = {
                    "requests": 0,
                    "successes": 0,
                    "failures": 0,
                    "avg_response_time": 0.0,
                    "total_cost": 0.0,
                }
                logger.info("NVIDIA provider initialized")
            except Exception as e:
                logger.error("Failed to initialize NVIDIA provider", error=str(e))

        if not self.providers:
            logger.warning("No LLM providers initialized! Check your API keys.")

    async def generate(
        self,
        request: LLMRequest,
        preferred_provider: Optional[str] = None,
        strategy: ProviderStrategy = ProviderStrategy.COST_OPTIMIZED,
    ) -> LLMResponse:
        """Generate response using the best available provider"""

        if preferred_provider and preferred_provider in self.providers:
            provider = self.providers[preferred_provider]
            if self.provider_health.get(
                preferred_provider, False
            ) and not self._is_resting(preferred_provider):
                return await self._generate_with_provider(provider, request)

        provider = self._select_provider(request, strategy)
        if not provider:
            return LLMResponse(
                content="",
                tokens_used=0,
                cost_estimate=0.0,
                provider="none",
                model="none",
                processing_time=0.0,
                success=False,
                error_message="No available providers",
            )

        return await self._generate_with_provider(provider, request)

    async def generate_with_failover(
        self,
        request: LLMRequest,
        preferred_provider: Optional[str] = None,
        strategy: ProviderStrategy = ProviderStrategy.COST_OPTIMIZED,
    ) -> LLMResponse:
        """Like generate(), but after a failure try each other provider once.

        Then providers whose failure may be brief are tried again, in turn, up
        to MAX_ATTEMPTS in total. If nothing works, the first failure is
        returned.
        """
        first = await self.generate(request, preferred_provider, strategy)
        if first.success or first.provider not in self.providers:
            return first

        tried = {first.provider}
        repeat_next = [first.provider] if self._is_worth_repeating(first) else []
        for alt in chain(
            (ProviderStrategy.PERFORMANCE, ProviderStrategy.BALANCED),
            repeat(ProviderStrategy.ROUND_ROBIN),
        ):
            provider = self._select_provider(request, alt, exclude=tried)
            if provider is None:
                break
            tried.add(provider.name)
            response = await self._generate_with_provider(provider, request)
            if response.success:
                return response
            if self._is_worth_repeating(response):
                repeat_next.append(provider.name)

        for _ in range(MAX_ATTEMPTS - len(tried)):
            if not repeat_next:
                break
            name = repeat_next.pop(0)
            response = await self._generate_with_provider(self.providers[name], request)
            if response.success:
                return response
            if self._is_worth_repeating(response):
                repeat_next.append(name)

        return first

    @staticmethod
    def _is_worth_repeating(failure: LLMResponse) -> bool:
        slow = min(SLOW_FAILURE_SECONDS, settings.llm_timeout_seconds)
        return failure.processing_time < slow and not PERMANENT_ERROR.match(
            failure.error_message or ""
        )

    def _is_resting(self, name: str) -> bool:
        return time.monotonic() < self._rest_until.get(name, 0.0)

    def _rest_if_failing(self, name: str) -> None:
        if self._failures_in_a_row.get(name, 0) >= REST_AFTER_FAILURES:
            self._rest_until[name] = time.monotonic() + REST_SECONDS

    def _select_provider(
        self,
        request: LLMRequest,
        strategy: ProviderStrategy,
        exclude: Collection[str] = (),
    ) -> Optional[BaseLLMProvider]:
        """Select the best provider based on strategy

        Resting providers are used only when no other provider is left.
        """
        available_providers = [
            (name, provider)
            for name, provider in self.providers.items()
            if self.provider_health.get(name, False) and name not in exclude
        ]
        available_providers = [
            (name, provider)
            for name, provider in available_providers
            if not self._is_resting(name)
        ] or available_providers

        if not available_providers:
            return None

        if strategy == ProviderStrategy.COST_OPTIMIZED:
            return self._select_cheapest_provider(available_providers, request)
        elif strategy == ProviderStrategy.PERFORMANCE:
            return self._select_fastest_provider(available_providers)
        elif strategy == ProviderStrategy.BALANCED:
            return self._select_balanced_provider(available_providers, request)
        else:
            return self._select_round_robin_provider(available_providers)

    def _select_cheapest_provider(
        self, providers: List[tuple], request: LLMRequest
    ) -> BaseLLMProvider:
        """Select provider with lowest estimated cost"""
        best_provider = None
        lowest_cost = float("inf")

        for name, provider in providers:
            prompt_tokens = provider.get_token_count(request.prompt)
            estimated_completion_tokens = min(request.max_tokens or 1000, 1000)

            cost = provider.estimate_cost(
                prompt_tokens, estimated_completion_tokens, provider.default_model
            )

            if cost < lowest_cost:
                lowest_cost = cost
                best_provider = provider

        return best_provider or providers[0][1]

    def _select_fastest_provider(self, providers: List[tuple]) -> BaseLLMProvider:
        """Select provider with best average response time"""
        best_provider = None
        best_time = float("inf")

        for name, provider in providers:
            avg_time = self.provider_stats[name]["avg_response_time"]
            if avg_time < best_time:
                best_time = avg_time
                best_provider = provider

        return best_provider or providers[0][1]

    def _select_balanced_provider(
        self, providers: List[tuple], request: LLMRequest
    ) -> BaseLLMProvider:
        """Select provider balancing cost and performance"""
        best_provider = None
        best_score = float("inf")

        for name, provider in providers:
            prompt_tokens = provider.get_token_count(request.prompt)
            estimated_completion_tokens = min(request.max_tokens or 1000, 1000)
            cost = provider.estimate_cost(
                prompt_tokens, estimated_completion_tokens, provider.default_model
            )

            avg_time = self.provider_stats[name]["avg_response_time"]
            normalized_time = avg_time / 10.0

            score = cost + normalized_time

            if score < best_score:
                best_score = score
                best_provider = provider

        return best_provider or providers[0][1]

    def _select_round_robin_provider(self, providers: List[tuple]) -> BaseLLMProvider:
        """Simple round-robin selection"""
        total_requests = sum(
            stats["requests"] for stats in self.provider_stats.values()
        )
        selected_index = total_requests % len(providers)
        return providers[selected_index][1]

    async def _generate_with_provider(
        self, provider: BaseLLMProvider, request: LLMRequest
    ) -> LLMResponse:
        """Generate response with specific provider and update stats"""
        provider_name = provider.name

        try:
            self.provider_stats[provider_name]["requests"] += 1
            # When a rest has ended, this request tests the provider: rest it
            # again now so that others do not wait on it at the same time.
            self._rest_if_failing(provider_name)

            limit = settings.llm_timeout_seconds
            try:
                response = await asyncio.wait_for(
                    provider.generate(request), timeout=limit
                )
            except TimeoutError:
                response = LLMResponse(
                    content="",
                    tokens_used=0,
                    cost_estimate=0.0,
                    provider=provider_name,
                    model=provider.default_model,
                    processing_time=limit,
                    success=False,
                    error_message=f"No answer within {limit:g}s",
                )

            if response.success:
                self.provider_stats[provider_name]["successes"] += 1
                self.provider_health[provider_name] = True
                self._failures_in_a_row[provider_name] = 0
                self._rest_until.pop(provider_name, None)
            else:
                self.provider_stats[provider_name]["failures"] += 1
                self._failures_in_a_row[provider_name] = (
                    self._failures_in_a_row.get(provider_name, 0) + 1
                )
                self._rest_if_failing(provider_name)

            stats = self.provider_stats[provider_name]
            current_avg = stats["avg_response_time"]
            total_requests = stats["requests"]
            stats["avg_response_time"] = (
                current_avg * (total_requests - 1) + response.processing_time
            ) / total_requests

            stats["total_cost"] += response.cost_estimate

            return response

        except Exception as e:
            self.provider_stats[provider_name]["failures"] += 1
            logger.error(f"Provider {provider_name} failed", error=str(e))

            stats = self.provider_stats[provider_name]
            failure_rate = stats["failures"] / max(stats["requests"], 1)
            if failure_rate > 0.5:
                self.provider_health[provider_name] = False

            return LLMResponse(
                content="",
                tokens_used=0,
                cost_estimate=0.0,
                provider=provider_name,
                model=provider.default_model,
                processing_time=0.0,
                success=False,
                error_message=str(e),
            )

    def get_provider_stats(self) -> Dict[str, Any]:
        """Get comprehensive provider statistics"""
        return {
            "providers": list(self.providers.keys()),
            "health": self.provider_health.copy(),
            "stats": self.provider_stats.copy(),
            "total_providers": len(self.providers),
        }

    async def health_check(self) -> Dict[str, bool]:
        """Perform health check on all providers"""
        health_results = {}

        test_request = LLMRequest(
            prompt="Hello, this is a health check.", max_tokens=10
        )

        for name, provider in self.providers.items():
            try:
                response = await provider.generate(test_request)
                health_results[name] = response.success
                self.provider_health[name] = response.success
            except Exception as e:
                health_results[name] = False
                self.provider_health[name] = False
                logger.error(f"Health check failed for {name}", error=str(e))

        return health_results

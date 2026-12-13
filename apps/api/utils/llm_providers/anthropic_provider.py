import time
from typing import List, Optional
import asyncio
import time as _time
from app.config import settings
from anthropic import AsyncAnthropic
from .base import BaseLLMProvider, LLMRequest, LLMResponse, ProviderCapabilities


class AnthropicProvider(BaseLLMProvider):
    def __init__(self, api_key: str, model: Optional[str] = None):
        super().__init__(api_key, model)
        self.client = AsyncAnthropic(api_key=api_key)
        self._default_model = model or "claude-3-5-haiku-20241022"

        self.pricing = {
            "claude-3-5-sonnet-20241022": {"input": 0.003, "output": 0.015},
            "claude-3-5-haiku-20241022": {"input": 0.0008, "output": 0.004},
            "claude-3-opus-20240229": {"input": 0.015, "output": 0.075},
        }

    async def generate(self, request: LLMRequest) -> LLMResponse:
        start_time = time.time()
        model = request.model or self._default_model

        try:
            messages = [{"role": "user", "content": request.prompt}]

            response = await self.client.messages.create(
                model=model,
                max_tokens=request.max_tokens or 4096,
                extra_body={"temperature": request.temperature},
                system=request.system_prompt or "",
                messages=messages,
            )

            content = response.content[0].text if response.content else ""

            input_tokens = (
                response.usage.input_tokens if hasattr(response, "usage") else 0
            )
            output_tokens = (
                response.usage.output_tokens if hasattr(response, "usage") else 0
            )
            tokens_used = input_tokens + output_tokens

            processing_time = time.time() - start_time
            cost_estimate = self.estimate_cost(input_tokens, output_tokens, model)

            return LLMResponse(
                content=content,
                tokens_used=tokens_used,
                cost_estimate=cost_estimate,
                provider="anthropic",
                model=model,
                processing_time=processing_time,
                success=True,
            )

        except Exception as e:
            return LLMResponse(
                content="",
                tokens_used=0,
                cost_estimate=0.0,
                provider="anthropic",
                model=model,
                processing_time=time.time() - start_time,
                success=False,
                error_message=str(e),
            )

    def get_available_models(self) -> List[str]:
        return [
            "claude-3-5-sonnet-20241022",
            "claude-3-5-haiku-20241022",
            "claude-3-opus-20240229",
        ]

    def estimate_cost(
        self, prompt_tokens: int, completion_tokens: int, model: str
    ) -> float:
        if model not in self.pricing:
            model = "claude-3-5-haiku-20241022"

        input_cost = (prompt_tokens / 1000) * self.pricing[model]["input"]
        output_cost = (completion_tokens / 1000) * self.pricing[model]["output"]
        return input_cost + output_cost

    def get_token_count(self, text: str) -> int:
        return len(text) // 3.5

    @property
    def default_model(self) -> str:
        return self._default_model

    def get_capabilities(self, model: str) -> ProviderCapabilities:
        base_capabilities = {
            "claude-3-5-sonnet-20241022": ProviderCapabilities(
                max_tokens=200000,
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=True,
                cost_per_1k_input_tokens=0.003,
                cost_per_1k_output_tokens=0.015,
                requests_per_minute=5000,
            ),
            "claude-3-5-haiku-20241022": ProviderCapabilities(
                max_tokens=200000,
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=True,
                cost_per_1k_input_tokens=0.0008,
                cost_per_1k_output_tokens=0.004,
                requests_per_minute=5000,
            ),
        }

        return base_capabilities.get(
            model, base_capabilities["claude-3-5-haiku-20241022"]
        )

    async def generate_batch(self, requests: List[LLMRequest]) -> List[LLMResponse]:
        """Anthropic Message Batches end-to-end when feature flag is enabled.

        Fallback: concurrent per-request generate.
        """
        if not getattr(settings, "use_anthropic_batch_api", False):
            semaphore = asyncio.Semaphore(8)

            async def _run(req: LLMRequest) -> LLMResponse:
                async with semaphore:
                    return await self.generate(req)

            return await asyncio.gather(*[_run(r) for r in requests])

        try:
            reqs = []
            for i, r in enumerate(requests):
                messages = []
                messages.append({"role": "user", "content": r.prompt})
                params = {
                    "model": r.model or self._default_model,
                    "max_tokens": r.max_tokens or 1024,
                    "messages": messages,
                }
                if r.system_prompt:
                    params["system"] = r.system_prompt
                reqs.append({"custom_id": f"req-{i}", "params": params})

            # No SDK retries and a 60s timeout: any failure falls back to
            # per-request generate below, which has its own retries.
            client = self.client.with_options(max_retries=0, timeout=60)

            batch = await client.messages.batches.create(requests=reqs)

            batch_id = batch.id
            start = _time.time()
            poll_interval = 3
            timeout = 300

            while True:
                info = await client.messages.batches.retrieve(batch_id)
                if info.processing_status == "ended":
                    break
                if _time.time() - start > timeout:
                    # Cancel so the fallback below does not pay twice.
                    try:
                        await client.messages.batches.cancel(batch_id)
                    except Exception:
                        pass
                    raise TimeoutError("Anthropic message batch timed out")
                await asyncio.sleep(poll_interval)

            if not info.results_url:
                semaphore = asyncio.Semaphore(8)

                async def _run(req: LLMRequest) -> LLMResponse:
                    async with semaphore:
                        return await self.generate(req)

                return await asyncio.gather(*[_run(r) for r in requests])

            by_id = {}
            async for item in await client.messages.batches.results(batch_id):
                by_id[item.custom_id] = item

            results: List[LLMResponse] = []
            for i, req in enumerate(requests):
                item = by_id.get(f"req-{i}")
                content = ""
                input_tokens = 0
                output_tokens = 0
                error_message = None
                if item is None:
                    error_message = "Anthropic batch result missing"
                elif item.result.type == "errored":
                    error_message = item.result.error.error.message
                elif item.result.type != "succeeded":
                    error_message = f"Anthropic batch request {item.result.type}"
                else:
                    message = item.result.message
                    texts = [getattr(b, "text", "") for b in message.content or []]
                    content = "\n".join([t for t in texts if t])
                    input_tokens = message.usage.input_tokens or 0
                    output_tokens = message.usage.output_tokens or 0
                total_tokens = input_tokens + output_tokens

                results.append(
                    LLMResponse(
                        content=content,
                        tokens_used=total_tokens,
                        cost_estimate=self.estimate_cost(
                            input_tokens,
                            output_tokens,
                            req.model or self._default_model,
                        ),
                        provider="anthropic",
                        model=req.model or self._default_model,
                        processing_time=0.0,
                        success=error_message is None,
                        error_message=error_message,
                    )
                )
            return results

        except Exception:
            semaphore = asyncio.Semaphore(8)

            async def _run(req: LLMRequest) -> LLMResponse:
                async with semaphore:
                    return await self.generate(req)

            return await asyncio.gather(*[_run(r) for r in requests])

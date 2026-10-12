import time
from typing import List, Optional
import asyncio
import httpx
import json
import time as _time
from app.config import settings
from anthropic import AsyncAnthropic
from .base import BaseLLMProvider, LLMRequest, LLMResponse, ProviderCapabilities


class AnthropicProvider(BaseLLMProvider):
    def __init__(self, api_key: str, model: Optional[str] = None):
        super().__init__(api_key, model)
        self.client = AsyncAnthropic(api_key=api_key)
        self._default_model = model or "claude-3-5-haiku-20241022"

        # Pricing per 1K tokens (as of latest known rates)
        self.pricing = {
            "claude-3-5-sonnet-20241022": {"input": 0.003, "output": 0.015},
            "claude-3-5-haiku-20241022": {"input": 0.0008, "output": 0.004},
            "claude-3-opus-20240229": {"input": 0.015, "output": 0.075},
        }

    async def generate(self, request: LLMRequest) -> LLMResponse:
        start_time = time.time()
        model = request.model or self._default_model

        try:
            # Anthropic uses a different message format
            messages = [{"role": "user", "content": request.prompt}]

            response = await self.client.messages.create(
                model=model,
                max_tokens=request.max_tokens or 4096,
                # anthropic>=1 dropped `temperature` from the signature; older
                # models (the defaults here) still honour it via extra_body.
                extra_body={"temperature": request.temperature},
                system=request.system_prompt or "",
                messages=messages,
            )

            content = response.content[0].text if response.content else ""

            # Calculate tokens (Anthropic provides usage info)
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
            model = "claude-3-5-haiku-20241022"  # fallback

        input_cost = (prompt_tokens / 1000) * self.pricing[model]["input"]
        output_cost = (completion_tokens / 1000) * self.pricing[model]["output"]
        return input_cost + output_cost

    def get_token_count(self, text: str) -> int:
        # Anthropic token estimation (rough approximation)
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
            # Build batch request array
            reqs = []
            for i, r in enumerate(requests):
                messages = []
                # Anthropic supports system as a separate param
                messages.append({"role": "user", "content": r.prompt})
                params = {
                    "model": r.model or self._default_model,
                    "max_tokens": r.max_tokens or 1024,
                    "messages": messages,
                }
                if r.system_prompt:
                    params["system"] = r.system_prompt
                reqs.append({"custom_id": f"req-{i}", "params": params})

            headers = {
                "x-api-key": self.api_key,
                "anthropic-version": "2023-06-01",
                "content-type": "application/json",
            }

            async with httpx.AsyncClient(timeout=60) as client:
                create = await client.post(
                    "https://api.anthropic.com/v1/messages/batches",
                    headers=headers,
                    json={"requests": reqs},
                )
                create.raise_for_status()
                batch = create.json()

                batch_id = batch.get("id")
                start = _time.time()
                poll_interval = 3
                timeout = 300

                while True:
                    status_resp = await client.get(
                        f"https://api.anthropic.com/v1/messages/batches/{batch_id}",
                        headers=headers,
                    )
                    status_resp.raise_for_status()
                    info = status_resp.json()
                    processing = info.get("processing_status") or info.get("status")
                    if processing in ("ended", "completed", "complete", "failed"):
                        break
                    if _time.time() - start > timeout:
                        raise TimeoutError("Anthropic message batch timed out")
                    await asyncio.sleep(poll_interval)

                # Fetch results: prefer results_url if present
                results_url = info.get("results_url") or info.get("result_url")
                if not results_url:
                    # Fallback to concurrent requests
                    semaphore = asyncio.Semaphore(8)

                    async def _run(req: LLMRequest) -> LLMResponse:
                        async with semaphore:
                            return await self.generate(req)

                    return await asyncio.gather(*[_run(r) for r in requests])

                rget = await client.get(results_url, headers=headers)
                rget.raise_for_status()
                raw = rget.text
                lines = [json.loads(l) for l in raw.splitlines() if l.strip()]
                by_id = {item.get("custom_id"): item for item in lines}

                results: List[LLMResponse] = []
                for i, req in enumerate(requests):
                    item = by_id.get(f"req-{i}") or {}
                    resp = item.get("response") or item.get("result") or {}
                    # Extract content: Anthropic message content is a list of blocks
                    content = ""
                    blocks = resp.get("content") or []
                    if isinstance(blocks, list) and blocks:
                        texts = [
                            b.get("text", "") for b in blocks if isinstance(b, dict)
                        ]
                        content = "\n".join([t for t in texts if t])
                    usage = resp.get("usage") or {}
                    input_tokens = usage.get("input_tokens", 0)
                    output_tokens = usage.get("output_tokens", 0)
                    total_tokens = (input_tokens or 0) + (output_tokens or 0)

                    results.append(
                        LLMResponse(
                            content=content,
                            tokens_used=total_tokens,
                            cost_estimate=self.estimate_cost(
                                input_tokens or 0,
                                output_tokens or 0,
                                req.model or self._default_model,
                            ),
                            provider="anthropic",
                            model=req.model or self._default_model,
                            processing_time=0.0,
                            success=True,
                        )
                    )
                return results

        except Exception:
            # Graceful fallback
            semaphore = asyncio.Semaphore(8)

            async def _run(req: LLMRequest) -> LLMResponse:
                async with semaphore:
                    return await self.generate(req)

            return await asyncio.gather(*[_run(r) for r in requests])

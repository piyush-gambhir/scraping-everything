import time
from typing import List, Optional
import asyncio
import httpx
import json
import time as _time
from app.config import settings
import google.generativeai as genai
from .base import BaseLLMProvider, LLMRequest, LLMResponse, ProviderCapabilities


class GoogleProvider(BaseLLMProvider):
    def __init__(self, api_key: str, model: Optional[str] = None):
        super().__init__(api_key, model)
        genai.configure(api_key=api_key)
        self._default_model = model or "gemini-1.5-flash"

        # Pricing per 1K tokens (as of latest known rates)
        self.pricing = {
            "gemini-1.5-pro": {"input": 0.00125, "output": 0.005},
            "gemini-1.5-flash": {"input": 0.000075, "output": 0.0003},
            "gemini-1.0-pro": {"input": 0.0005, "output": 0.0015},
        }

    async def generate(self, request: LLMRequest) -> LLMResponse:
        start_time = time.time()
        model_name = request.model or self._default_model

        try:
            model = genai.GenerativeModel(model_name)

            # Prepare the prompt
            prompt_parts = []
            if request.system_prompt:
                prompt_parts.append(f"System: {request.system_prompt}")
            prompt_parts.append(f"User: {request.prompt}")

            full_prompt = "\n\n".join(prompt_parts)

            # Configure generation
            generation_config = genai.types.GenerationConfig(
                max_output_tokens=request.max_tokens,
                temperature=request.temperature,
            )

            # Generate response
            response = await model.generate_content_async(
                full_prompt, generation_config=generation_config
            )

            content = response.text if response.text else ""

            # Estimate token usage (Gemini doesn't provide exact counts in free tier)
            input_tokens = self.get_token_count(full_prompt)
            output_tokens = self.get_token_count(content)
            total_tokens = input_tokens + output_tokens

            processing_time = time.time() - start_time
            cost_estimate = self.estimate_cost(input_tokens, output_tokens, model_name)

            return LLMResponse(
                content=content,
                tokens_used=total_tokens,
                cost_estimate=cost_estimate,
                provider="google",
                model=model_name,
                processing_time=processing_time,
                success=True,
            )

        except Exception as e:
            return LLMResponse(
                content="",
                tokens_used=0,
                cost_estimate=0.0,
                provider="google",
                model=model_name,
                processing_time=time.time() - start_time,
                success=False,
                error_message=str(e),
            )

    def get_available_models(self) -> List[str]:
        return ["gemini-1.5-pro", "gemini-1.5-flash", "gemini-1.0-pro"]

    def estimate_cost(
        self, prompt_tokens: int, completion_tokens: int, model: str
    ) -> float:
        if model not in self.pricing:
            model = "gemini-1.5-flash"  # fallback

        input_cost = (prompt_tokens / 1000) * self.pricing[model]["input"]
        output_cost = (completion_tokens / 1000) * self.pricing[model]["output"]
        return input_cost + output_cost

    def get_token_count(self, text: str) -> int:
        # Rough estimation for Gemini (similar to GPT)
        return len(text) // 4

    @property
    def default_model(self) -> str:
        return self._default_model

    def get_capabilities(self, model: str) -> ProviderCapabilities:
        base_capabilities = {
            "gemini-1.5-pro": ProviderCapabilities(
                max_tokens=2097152,  # 2M tokens context
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=True,
                cost_per_1k_input_tokens=0.00125,
                cost_per_1k_output_tokens=0.005,
                requests_per_minute=360,
            ),
            "gemini-1.5-flash": ProviderCapabilities(
                max_tokens=1048576,  # 1M tokens context
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=True,
                cost_per_1k_input_tokens=0.000075,
                cost_per_1k_output_tokens=0.0003,
                requests_per_minute=1000,
            ),
            "gemini-1.0-pro": ProviderCapabilities(
                max_tokens=32768,
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=False,
                cost_per_1k_input_tokens=0.0005,
                cost_per_1k_output_tokens=0.0015,
                requests_per_minute=60,
            ),
        }

        return base_capabilities.get(model, base_capabilities["gemini-1.5-flash"])

    async def generate_batch(self, requests: List[LLMRequest]) -> List[LLMResponse]:
        """Gemini Batch Mode end-to-end when feature flag is enabled.

        Fallback: concurrent per-request generate.
        """
        if not getattr(settings, "use_gemini_batch_api", False):
            semaphore = asyncio.Semaphore(8)

            async def _run(req: LLMRequest) -> LLMResponse:
                async with semaphore:
                    return await self.generate(req)

            return await asyncio.gather(*[_run(r) for r in requests])

        try:
            # Gemini Batch Mode: use configured endpoint if provided
            lines = []
            for i, r in enumerate(requests):
                parts = []
                if r.system_prompt:
                    parts.append(f"System: {r.system_prompt}")
                parts.append(f"User: {r.prompt}")
                payload = {
                    "custom_id": f"req-{i}",
                    "model": r.model or self._default_model,
                    "input": "\n\n".join(parts),
                    "max_output_tokens": r.max_tokens,
                    "temperature": r.temperature,
                }
                lines.append(json.dumps(payload))

            jsonl = "\n".join(lines)

            endpoint = (
                settings.gemini_batch_endpoint
                or "https://generativelanguage.googleapis.com/v1beta/batches"
            )
            headers = {"Content-Type": "application/json"}

            async with httpx.AsyncClient(timeout=60) as client:
                # Create batch job
                create = await client.post(
                    endpoint,
                    params={"key": settings.google_api_key},
                    json={"requests_jsonl": jsonl, "model": self._default_model},
                    headers=headers,
                )
                create.raise_for_status()
                job = create.json()
                job_id = job.get("name") or job.get("id")

                # Poll
                start = _time.time()
                poll_interval = 3
                timeout = 300
                while True:
                    status = await client.get(
                        f"{endpoint}/{job_id}", params={"key": settings.google_api_key}
                    )
                    status.raise_for_status()
                    info = status.json()
                    if info.get("done") or info.get("state") in ("SUCCEEDED", "FAILED"):
                        break
                    if _time.time() - start > timeout:
                        raise TimeoutError("Gemini batch timed out")
                    await asyncio.sleep(poll_interval)

                # Fetch results
                # If your account returns output via file storage, adapt here accordingly.
                outputs = info.get("result", {}).get("responses", []) or info.get(
                    "responses", []
                )
                results: List[LLMResponse] = []
                for i, out in enumerate(outputs):
                    content = out.get("text", "") or out.get("content", "")
                    # Token estimations
                    input_tokens = self.get_token_count(requests[i].prompt)
                    output_tokens = self.get_token_count(content)
                    results.append(
                        LLMResponse(
                            content=content,
                            tokens_used=input_tokens + output_tokens,
                            cost_estimate=self.estimate_cost(
                                input_tokens,
                                output_tokens,
                                requests[i].model or self._default_model,
                            ),
                            provider="google",
                            model=requests[i].model or self._default_model,
                            processing_time=0.0,
                            success=True,
                        )
                    )
                return results

        except Exception:
            # Fallback concurrent
            semaphore = asyncio.Semaphore(8)

            async def _run(req: LLMRequest) -> LLMResponse:
                async with semaphore:
                    return await self.generate(req)

            return await asyncio.gather(*[_run(r) for r in requests])

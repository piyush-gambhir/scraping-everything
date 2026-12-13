import time
from typing import List, Optional
import asyncio
import time as _time
from app.config import settings
from google import genai
from google.genai import types
from .base import BaseLLMProvider, LLMRequest, LLMResponse, ProviderCapabilities

# Overall deadline for one generate() call, retries included.
GENERATE_DEADLINE_SECONDS = 600


class GoogleProvider(BaseLLMProvider):
    def __init__(self, api_key: str, model: Optional[str] = None):
        super().__init__(api_key, model)
        # Same policy as google-generativeai's default for generate_content:
        # retry only 503, backoff from 1s (x1.3, capped at 10s), all within
        # one 600s deadline. The SDK also retries timeouts and connection
        # errors, so generate() enforces the overall deadline itself.
        self.client = genai.Client(
            api_key=api_key,
            http_options=types.HttpOptions(
                timeout=600_000,
                retry_options=types.HttpRetryOptions(
                    attempts=67,
                    initial_delay=1.0,
                    max_delay=10.0,
                    exp_base=1.3,
                    jitter=0.0,
                    http_status_codes=[503],
                ),
            ),
        )
        # Batch calls: 60s timeout and no retries. Any failure falls back to
        # per-request generate.
        self.batch_client = genai.Client(
            api_key=api_key,
            http_options=types.HttpOptions(
                timeout=60_000,
                retry_options=types.HttpRetryOptions(attempts=1),
            ),
        )
        self._default_model = model or "gemini-1.5-flash"

        self.pricing = {
            "gemini-1.5-pro": {"input": 0.00125, "output": 0.005},
            "gemini-1.5-flash": {"input": 0.000075, "output": 0.0003},
            "gemini-1.0-pro": {"input": 0.0005, "output": 0.0015},
        }

    async def generate(self, request: LLMRequest) -> LLMResponse:
        start_time = time.time()
        model_name = request.model or self._default_model

        try:
            prompt_parts = []
            if request.system_prompt:
                prompt_parts.append(f"System: {request.system_prompt}")
            prompt_parts.append(f"User: {request.prompt}")

            full_prompt = "\n\n".join(prompt_parts)

            generation_config = types.GenerateContentConfig(
                max_output_tokens=request.max_tokens,
                temperature=request.temperature,
            )

            try:
                response = await asyncio.wait_for(
                    self.client.aio.models.generate_content(
                        model=model_name,
                        contents=full_prompt,
                        config=generation_config,
                    ),
                    timeout=GENERATE_DEADLINE_SECONDS,
                )
            except TimeoutError:
                raise TimeoutError(
                    f"Gemini request exceeded {GENERATE_DEADLINE_SECONDS}s deadline"
                )

            # A response with no text (blocked or empty) is reported as a
            # failure, as response.text raised in google-generativeai.
            if response.text is None:
                raise ValueError(
                    "Gemini response has no text "
                    f"(prompt_feedback={response.prompt_feedback})"
                )
            content = response.text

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
            model = "gemini-1.5-flash"

        input_cost = (prompt_tokens / 1000) * self.pricing[model]["input"]
        output_cost = (completion_tokens / 1000) * self.pricing[model]["output"]
        return input_cost + output_cost

    def get_token_count(self, text: str) -> int:
        return len(text) // 4

    @property
    def default_model(self) -> str:
        return self._default_model

    def get_capabilities(self, model: str) -> ProviderCapabilities:
        base_capabilities = {
            "gemini-1.5-pro": ProviderCapabilities(
                max_tokens=2097152,
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=True,
                cost_per_1k_input_tokens=0.00125,
                cost_per_1k_output_tokens=0.005,
                requests_per_minute=360,
            ),
            "gemini-1.5-flash": ProviderCapabilities(
                max_tokens=1048576,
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
            src = []
            for r in requests:
                parts = []
                if r.system_prompt:
                    parts.append(f"System: {r.system_prompt}")
                parts.append(f"User: {r.prompt}")
                src.append(
                    types.InlinedRequest(
                        contents="\n\n".join(parts),
                        config=types.GenerateContentConfig(
                            max_output_tokens=r.max_tokens,
                            temperature=r.temperature,
                        ),
                    )
                )

            client = self.batch_client.aio
            job = await client.batches.create(model=self._default_model, src=src)

            start = _time.time()
            poll_interval = 3
            timeout = 300
            while True:
                job = await client.batches.get(name=job.name)
                if job.done:
                    break
                if _time.time() - start > timeout:
                    # Cancel so the fallback below does not pay twice.
                    try:
                        await client.batches.cancel(name=job.name)
                    except Exception:
                        pass
                    raise TimeoutError("Gemini batch timed out")
                await asyncio.sleep(poll_interval)

            outputs = (job.dest.inlined_responses if job.dest else None) or []
            # A failed, cancelled or expired job, or one with missing
            # responses, goes to the per-request fallback instead of
            # returning fewer results than requests.
            if job.state != types.JobState.JOB_STATE_SUCCEEDED or len(outputs) != len(
                requests
            ):
                raise RuntimeError(
                    f"Gemini batch ended in {job.state} with "
                    f"{len(outputs)}/{len(requests)} responses"
                )
            results: List[LLMResponse] = []
            for i, out in enumerate(outputs):
                text = out.response.text if out.response else None
                content = text or ""
                error_message = None
                if out.error is not None:
                    error_message = out.error.message or "Gemini batch item failed"
                elif text is None:
                    error_message = (
                        "Gemini response has no text (prompt_feedback="
                        f"{out.response.prompt_feedback if out.response else None})"
                    )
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

from typing import List
import time
from together import AsyncTogether

from .base import BaseLLMProvider, LLMRequest, LLMResponse, ProviderCapabilities


class TogetherProvider(BaseLLMProvider):
    def __init__(
        self, api_key: str, model: str = "meta-llama/Meta-Llama-3.1-8B-Instruct-Turbo"
    ):
        super().__init__(api_key, model)
        self._default_model = model
        # 60s timeout and no SDK retries: errors come back to the caller
        # as success=False.
        self.client = AsyncTogether(api_key=api_key, max_retries=0, timeout=60)
        self.pricing = {"default": {"input": 0.0004, "output": 0.0008}}

    async def generate(self, request: LLMRequest) -> LLMResponse:
        start = time.time()
        try:
            messages = []
            if request.system_prompt:
                messages.append({"role": "system", "content": request.system_prompt})
            messages.append({"role": "user", "content": request.prompt})

            body = {
                "model": request.model or self._default_model,
                "messages": messages,
                "temperature": request.temperature,
                "max_tokens": request.max_tokens,
                "response_format": {"type": "json_object"}
                if request.json_mode
                else None,
            }
            body = {k: v for k, v in body.items() if v is not None}

            data = await self.client.chat.completions.create(**body)

            content = (data.choices[0].message.content if data.choices else None) or ""
            usage = data.usage
            prompt_tokens = usage.prompt_tokens if usage else 0
            completion_tokens = usage.completion_tokens if usage else 0
            total_tokens = (
                usage.total_tokens if usage else prompt_tokens + completion_tokens
            )

            return LLMResponse(
                content=content,
                tokens_used=total_tokens,
                cost_estimate=self.estimate_cost(
                    prompt_tokens, completion_tokens, self._default_model
                ),
                provider="together",
                model=request.model or self._default_model,
                processing_time=time.time() - start,
                success=True,
            )
        except Exception as e:
            return LLMResponse(
                content="",
                tokens_used=0,
                cost_estimate=0.0,
                provider="together",
                model=request.model or self._default_model,
                processing_time=time.time() - start,
                success=False,
                error_message=str(e),
            )

    def get_available_models(self) -> List[str]:
        return [self._default_model]

    def estimate_cost(
        self, prompt_tokens: int, completion_tokens: int, model: str
    ) -> float:
        p = self.pricing["default"]
        return (prompt_tokens / 1000) * p["input"] + (completion_tokens / 1000) * p[
            "output"
        ]

    def get_token_count(self, text: str) -> int:
        return len(text) // 4

    @property
    def default_model(self) -> str:
        return self._default_model

    def get_capabilities(self, model: str) -> ProviderCapabilities:
        return ProviderCapabilities(
            max_tokens=32768,
            supports_json_mode=True,
            supports_function_calling=False,
            supports_vision=False,
            cost_per_1k_input_tokens=self.pricing["default"]["input"],
            cost_per_1k_output_tokens=self.pricing["default"]["output"],
            requests_per_minute=600,
        )

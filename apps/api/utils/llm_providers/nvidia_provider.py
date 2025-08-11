from typing import List
import time
import httpx

from .base import BaseLLMProvider, LLMRequest, LLMResponse, ProviderCapabilities


class NvidiaProvider(BaseLLMProvider):
    """Minimal NVIDIA NIM text generation provider via REST.

    Expects an endpoint base like 'https://ai.api.nvidia.com/v1'
    and a model name like 'nvidia/llama-3.1-8b-instruct'.
    """

    def __init__(
        self,
        api_key: str,
        model: str = "nvidia/llama-3.1-8b-instruct",
        endpoint: str = "https://ai.api.nvidia.com/v1",
    ):
        super().__init__(api_key, model)
        self._default_model = model
        self.endpoint = endpoint.rstrip("/")
        self.pricing = {"default": {"input": 0.0005, "output": 0.0010}}

    async def generate(self, request: LLMRequest) -> LLMResponse:
        start = time.time()
        try:
            headers = {
                "Authorization": f"Bearer {self.api_key}",
                "Content-Type": "application/json",
            }
            url = f"{self.endpoint}/chat/completions"
            messages = []
            if request.system_prompt:
                messages.append({"role": "system", "content": request.system_prompt})
            messages.append({"role": "user", "content": request.prompt})
            payload = {
                "model": request.model or self._default_model,
                "messages": messages,
                "temperature": request.temperature,
                "max_tokens": request.max_tokens,
            }
            async with httpx.AsyncClient(timeout=60) as client:
                resp = await client.post(url, headers=headers, json=payload)
                resp.raise_for_status()
                data = resp.json()

            content = (
                (data.get("choices") or [{}])[0].get("message", {}).get("content", "")
            )
            usage = data.get("usage") or {}
            prompt_tokens = usage.get("prompt_tokens", 0)
            completion_tokens = usage.get("completion_tokens", 0)
            total_tokens = usage.get("total_tokens", prompt_tokens + completion_tokens)

            return LLMResponse(
                content=content,
                tokens_used=total_tokens,
                cost_estimate=self.estimate_cost(
                    prompt_tokens, completion_tokens, self._default_model
                ),
                provider="nvidia",
                model=request.model or self._default_model,
                processing_time=time.time() - start,
                success=True,
            )
        except Exception as e:
            return LLMResponse(
                content="",
                tokens_used=0,
                cost_estimate=0.0,
                provider="nvidia",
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
            supports_json_mode=False,
            supports_function_calling=False,
            supports_vision=False,
            cost_per_1k_input_tokens=self.pricing["default"]["input"],
            cost_per_1k_output_tokens=self.pricing["default"]["output"],
            requests_per_minute=600,
        )

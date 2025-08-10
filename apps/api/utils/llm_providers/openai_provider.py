import time
import tiktoken
from typing import List, Optional
from openai import AsyncOpenAI
from .base import BaseLLMProvider, LLMRequest, LLMResponse, ProviderCapabilities


class OpenAIProvider(BaseLLMProvider):
    def __init__(self, api_key: str, model: Optional[str] = None):
        super().__init__(api_key, model)
        self.client = AsyncOpenAI(api_key=api_key)
        self._default_model = model or "gpt-4o-mini"
        
        # Pricing per 1K tokens (as of latest known rates)
        self.pricing = {
            "gpt-4o": {"input": 0.005, "output": 0.015},
            "gpt-4o-mini": {"input": 0.000150, "output": 0.000600},
            "gpt-4-turbo": {"input": 0.010, "output": 0.030},
            "gpt-3.5-turbo": {"input": 0.0015, "output": 0.002},
        }
    
    async def generate(self, request: LLMRequest) -> LLMResponse:
        start_time = time.time()
        model = request.model or self._default_model
        
        try:
            messages = []
            if request.system_prompt:
                messages.append({"role": "system", "content": request.system_prompt})
            messages.append({"role": "user", "content": request.prompt})
            
            response = await self.client.chat.completions.create(
                model=model,
                messages=messages,
                max_tokens=request.max_tokens,
                temperature=request.temperature,
                response_format={"type": "json_object"} if request.json_mode else {"type": "text"}
            )
            
            content = response.choices[0].message.content or ""
            tokens_used = response.usage.total_tokens if response.usage else 0
            
            processing_time = time.time() - start_time
            cost_estimate = self.estimate_cost(
                response.usage.prompt_tokens if response.usage else 0,
                response.usage.completion_tokens if response.usage else 0,
                model
            )
            
            return LLMResponse(
                content=content,
                tokens_used=tokens_used,
                cost_estimate=cost_estimate,
                provider="openai",
                model=model,
                processing_time=processing_time,
                success=True
            )
            
        except Exception as e:
            return LLMResponse(
                content="",
                tokens_used=0,
                cost_estimate=0.0,
                provider="openai",
                model=model,
                processing_time=time.time() - start_time,
                success=False,
                error_message=str(e)
            )
    
    def get_available_models(self) -> List[str]:
        return ["gpt-4o", "gpt-4o-mini", "gpt-4-turbo", "gpt-3.5-turbo"]
    
    def estimate_cost(self, prompt_tokens: int, completion_tokens: int, model: str) -> float:
        if model not in self.pricing:
            model = "gpt-4o-mini"  # fallback
        
        input_cost = (prompt_tokens / 1000) * self.pricing[model]["input"]
        output_cost = (completion_tokens / 1000) * self.pricing[model]["output"]
        return input_cost + output_cost
    
    def get_token_count(self, text: str) -> int:
        try:
            encoding = tiktoken.encoding_for_model(self._default_model)
            return len(encoding.encode(text))
        except:
            # Fallback estimation: ~4 chars per token
            return len(text) // 4
    
    @property
    def default_model(self) -> str:
        return self._default_model
    
    def get_capabilities(self, model: str) -> ProviderCapabilities:
        base_capabilities = {
            "gpt-4o": ProviderCapabilities(
                max_tokens=128000,
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=True,
                cost_per_1k_input_tokens=0.005,
                cost_per_1k_output_tokens=0.015,
                requests_per_minute=10000
            ),
            "gpt-4o-mini": ProviderCapabilities(
                max_tokens=128000,
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=True,
                cost_per_1k_input_tokens=0.000150,
                cost_per_1k_output_tokens=0.000600,
                requests_per_minute=10000
            )
        }
        
        return base_capabilities.get(model, base_capabilities["gpt-4o-mini"])
import time
from typing import List, Optional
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
                temperature=request.temperature,
                system=request.system_prompt or "",
                messages=messages
            )
            
            content = response.content[0].text if response.content else ""
            
            # Calculate tokens (Anthropic provides usage info)
            input_tokens = response.usage.input_tokens if hasattr(response, 'usage') else 0
            output_tokens = response.usage.output_tokens if hasattr(response, 'usage') else 0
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
                success=True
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
                error_message=str(e)
            )
    
    def get_available_models(self) -> List[str]:
        return [
            "claude-3-5-sonnet-20241022",
            "claude-3-5-haiku-20241022", 
            "claude-3-opus-20240229"
        ]
    
    def estimate_cost(self, prompt_tokens: int, completion_tokens: int, model: str) -> float:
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
                requests_per_minute=5000
            ),
            "claude-3-5-haiku-20241022": ProviderCapabilities(
                max_tokens=200000,
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=True,
                cost_per_1k_input_tokens=0.0008,
                cost_per_1k_output_tokens=0.004,
                requests_per_minute=5000
            )
        }
        
        return base_capabilities.get(model, base_capabilities["claude-3-5-haiku-20241022"])
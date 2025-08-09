import time
from typing import List, Optional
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
                full_prompt,
                generation_config=generation_config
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
                success=True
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
                error_message=str(e)
            )
    
    def get_available_models(self) -> List[str]:
        return ["gemini-1.5-pro", "gemini-1.5-flash", "gemini-1.0-pro"]
    
    def estimate_cost(self, prompt_tokens: int, completion_tokens: int, model: str) -> float:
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
                requests_per_minute=360
            ),
            "gemini-1.5-flash": ProviderCapabilities(
                max_tokens=1048576,  # 1M tokens context
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=True,
                cost_per_1k_input_tokens=0.000075,
                cost_per_1k_output_tokens=0.0003,
                requests_per_minute=1000
            ),
            "gemini-1.0-pro": ProviderCapabilities(
                max_tokens=32768,
                supports_json_mode=True,
                supports_function_calling=True,
                supports_vision=False,
                cost_per_1k_input_tokens=0.0005,
                cost_per_1k_output_tokens=0.0015,
                requests_per_minute=60
            )
        }
        
        return base_capabilities.get(model, base_capabilities["gemini-1.5-flash"])
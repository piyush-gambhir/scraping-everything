from typing import List, Dict, Any, Tuple
import asyncio
from collections import defaultdict
import structlog

from ..models.extraction import ExtractionRequest, ExtractionResult
from ..llm_providers.provider_manager import ProviderManager, ProviderStrategy

logger = structlog.get_logger()


class BatchOptimizer:
    """Optimize batch processing for cost and performance"""
    
    def __init__(self, provider_manager: ProviderManager):
        self.provider_manager = provider_manager
    
    def optimize_batch(
        self, 
        urls: List[str], 
        schema: Dict[str, Any],
        strategy: str = "cost_optimized"
    ) -> List[List[str]]:
        """Optimize batch processing by grouping URLs intelligently"""
        
        # Group URLs by domain for better caching
        domain_groups = self._group_by_domain(urls)
        
        # Create optimized batches
        optimized_batches = []
        
        for domain, domain_urls in domain_groups.items():
            # Split large domain groups into smaller batches
            batch_size = self._calculate_optimal_batch_size(len(domain_urls), strategy)
            
            for i in range(0, len(domain_urls), batch_size):
                batch = domain_urls[i:i + batch_size]
                optimized_batches.append(batch)
        
        logger.info("Batch optimization completed",
                   total_urls=len(urls),
                   total_batches=len(optimized_batches),
                   domains=len(domain_groups))
        
        return optimized_batches
    
    def _group_by_domain(self, urls: List[str]) -> Dict[str, List[str]]:
        """Group URLs by domain for better processing"""
        from urllib.parse import urlparse
        
        domain_groups = defaultdict(list)
        
        for url in urls:
            try:
                parsed = urlparse(url)
                domain = parsed.netloc.lower()
                domain_groups[domain].append(url)
            except Exception as e:
                logger.warning("Failed to parse URL", url=url, error=str(e))
                # Add to generic group
                domain_groups["unknown"].append(url)
        
        return dict(domain_groups)
    
    def _calculate_optimal_batch_size(self, url_count: int, strategy: str) -> int:
        """Calculate optimal batch size based on strategy"""
        
        if strategy == "cost_optimized":
            # Larger batches for cost optimization
            if url_count > 100:
                return 20
            elif url_count > 50:
                return 15
            else:
                return 10
        
        elif strategy == "performance":
            # Smaller batches for faster processing
            if url_count > 100:
                return 8
            elif url_count > 50:
                return 6
            else:
                return 5
        
        else:  # balanced
            if url_count > 100:
                return 12
            elif url_count > 50:
                return 10
            else:
                return 8
    
    async def process_batch_intelligently(
        self,
        urls: List[str],
        request: ExtractionRequest
    ) -> List[ExtractionResult]:
        """Process batch with intelligent optimizations"""
        
        # Optimize batch grouping
        batches = self.optimize_batch(urls, request.schema)
        
        # Process batches with optimal concurrency
        all_results = []
        semaphore = asyncio.Semaphore(3)  # Limit concurrent batches
        
        async def process_single_batch(batch_urls: List[str]) -> List[ExtractionResult]:
            async with semaphore:
                # Create batch request
                batch_request = request.copy()
                batch_request.urls = batch_urls
                
                # Import here to avoid circular imports
                from ..core.extraction_engine import ExtractionEngine
                engine = ExtractionEngine()
                
                return await engine.extract_batch(batch_request)
        
        # Process all batches concurrently
        tasks = [process_single_batch(batch) for batch in batches]
        batch_results = await asyncio.gather(*tasks, return_exceptions=True)
        
        # Flatten results
        for batch_result in batch_results:
            if isinstance(batch_result, Exception):
                logger.error("Batch processing failed", error=str(batch_result))
                continue
            
            all_results.extend(batch_result)
        
        return all_results
    
    def estimate_batch_cost(
        self,
        urls: List[str],
        schema: Dict[str, Any],
        provider: str = None
    ) -> Dict[str, Any]:
        """Estimate cost for batch processing"""
        
        # Rough estimation based on URL count and schema complexity
        schema_complexity = self._calculate_schema_complexity(schema)
        
        # Base token estimate per URL
        base_tokens_per_url = 1000  # Conservative estimate
        schema_tokens = schema_complexity * 100
        
        total_estimated_tokens = len(urls) * (base_tokens_per_url + schema_tokens)
        
        # Get provider costs
        if provider and provider in self.provider_manager.providers:
            provider_obj = self.provider_manager.providers[provider]
            estimated_cost = provider_obj.estimate_cost(
                int(total_estimated_tokens * 0.7),  # Input tokens
                int(total_estimated_tokens * 0.3),  # Output tokens
                provider_obj.default_model
            )
        else:
            # Average cost estimation
            estimated_cost = total_estimated_tokens * 0.002 / 1000  # $0.002 per 1K tokens
        
        return {
            "estimated_tokens": total_estimated_tokens,
            "estimated_cost": estimated_cost,
            "urls_count": len(urls),
            "schema_complexity": schema_complexity,
            "provider": provider or "auto"
        }
    
    def _calculate_schema_complexity(self, schema: Dict[str, Any]) -> int:
        """Calculate schema complexity score"""
        complexity = 0
        
        fields = schema.get('fields', [])
        complexity += len(fields)
        
        for field in fields:
            # Add complexity for nested fields
            if field.get('type') == 'object' and field.get('nested_fields'):
                complexity += len(field['nested_fields']) * 0.5
            
            # Add complexity for arrays
            if field.get('type') == 'array':
                complexity += 0.3
            
            # Add complexity for validation rules
            if field.get('validation_regex') or field.get('allowed_values'):
                complexity += 0.2
        
        return int(complexity)
    
    def recommend_provider(
        self,
        urls: List[str],
        schema: Dict[str, Any],
        priority: str = "cost"
    ) -> str:
        """Recommend best provider for batch job"""
        
        available_providers = list(self.provider_manager.providers.keys())
        
        if not available_providers:
            return None
        
        if priority == "cost":
            # Return cheapest provider
            cost_estimates = {}
            for provider in available_providers:
                estimate = self.estimate_batch_cost(urls, schema, provider)
                cost_estimates[provider] = estimate['estimated_cost']
            
            return min(cost_estimates.items(), key=lambda x: x[1])[0]
        
        elif priority == "performance":
            # Return fastest provider based on stats
            provider_stats = self.provider_manager.get_provider_stats()
            
            fastest_provider = None
            best_time = float('inf')
            
            for provider in available_providers:
                if provider in provider_stats['stats']:
                    avg_time = provider_stats['stats'][provider].get('avg_time', float('inf'))
                    if avg_time < best_time:
                        best_time = avg_time
                        fastest_provider = provider
            
            return fastest_provider or available_providers[0]
        
        else:  # balanced
            # Balance cost and performance
            scores = {}
            
            for provider in available_providers:
                cost_estimate = self.estimate_batch_cost(urls, schema, provider)
                cost_score = cost_estimate['estimated_cost']
                
                provider_stats = self.provider_manager.get_provider_stats()
                time_score = 1.0  # Default
                
                if provider in provider_stats['stats']:
                    time_score = provider_stats['stats'][provider].get('avg_time', 1.0)
                
                # Normalize and combine scores (lower is better)
                combined_score = (cost_score * 0.6) + (time_score * 0.4)
                scores[provider] = combined_score
            
            return min(scores.items(), key=lambda x: x[1])[0]
    
    def create_processing_plan(
        self,
        urls: List[str],
        schema: Dict[str, Any],
        strategy: str = "balanced"
    ) -> Dict[str, Any]:
        """Create comprehensive processing plan"""
        
        # Optimize batches
        batches = self.optimize_batch(urls, schema, strategy)
        
        # Recommend provider
        recommended_provider = self.recommend_provider(urls, schema, strategy)
        
        # Estimate costs and timing
        cost_estimate = self.estimate_batch_cost(urls, schema, recommended_provider)
        
        # Calculate estimated processing time
        estimated_time_per_url = 3.0  # seconds
        estimated_total_time = len(urls) * estimated_time_per_url / len(batches)  # Parallel processing
        
        return {
            "processing_strategy": strategy,
            "recommended_provider": recommended_provider,
            "batch_configuration": {
                "total_batches": len(batches),
                "batch_sizes": [len(batch) for batch in batches],
                "avg_batch_size": sum(len(batch) for batch in batches) / len(batches)
            },
            "cost_estimate": cost_estimate,
            "time_estimate": {
                "estimated_duration_seconds": estimated_total_time,
                "estimated_duration_minutes": estimated_total_time / 60
            },
            "optimization_notes": [
                f"URLs grouped by {len(set(self._group_by_domain(urls).keys()))} domains",
                f"Batch processing with {len(batches)} optimized batches",
                f"Recommended provider: {recommended_provider} for {strategy} strategy"
            ]
        }
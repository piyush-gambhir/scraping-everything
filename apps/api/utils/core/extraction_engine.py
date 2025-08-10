import asyncio
import time
import json
from typing import Dict, Any, List, Optional
import structlog

from ..models.schema import ExtractionSchema, SchemaValidator
from ..models.extraction import ExtractionRequest, ExtractionResult, ExtractionStatus
from utils.llm_providers.provider_manager import ProviderManager, ProviderStrategy
from utils.llm_providers.base import LLMRequest
from scrapers.playwright_scraper import PlaywrightScraper
from scrapers.base_scraper import BrowserConfig, ScrapingMode
from utils.compression import TokenCompressor
from utils.caching import CacheManager

logger = structlog.get_logger()


class ExtractionEngine:
    def __init__(self):
        self.provider_manager = ProviderManager()
        self.token_compressor = TokenCompressor()
        self.cache_manager = CacheManager()
        self._scrapers: Dict[str, PlaywrightScraper] = {}

    async def extract_single(self, request: ExtractionRequest) -> ExtractionResult:
        """Extract data from a single URL"""
        if not request.urls:
            return ExtractionResult(
                id=request.id,
                url="",
                status=ExtractionStatus.FAILED,
                error_message="No URLs provided",
            )

        url = request.urls[0]
        return await self._process_url(url, request)

    async def extract_batch(self, request: ExtractionRequest) -> List[ExtractionResult]:
        """Extract data from multiple URLs"""
        if not request.urls:
            return []

        # Process URLs concurrently with limit
        semaphore = asyncio.Semaphore(5)  # Limit concurrent requests

        async def process_with_semaphore(url: str) -> ExtractionResult:
            async with semaphore:
                return await self._process_url(url, request)

        tasks = [process_with_semaphore(url) for url in request.urls]
        results = await asyncio.gather(*tasks, return_exceptions=True)

        # Handle exceptions
        processed_results = []
        for i, result in enumerate(results):
            if isinstance(result, Exception):
                processed_results.append(
                    ExtractionResult(
                        id=f"{request.id}_{i}",
                        url=request.urls[i],
                        status=ExtractionStatus.FAILED,
                        error_message=str(result),
                    )
                )
            else:
                processed_results.append(result)

        return processed_results

    async def _process_url(
        self, url: str, request: ExtractionRequest
    ) -> ExtractionResult:
        """Process a single URL extraction"""
        start_time = time.time()
        result_id = f"{request.id}_{hash(url)}"

        try:
            # Check cache first if enabled
            if request.enable_caching:
                cached_result = await self.cache_manager.get(url, request.schema)
                if cached_result:
                    logger.info("Cache hit", url=url)
                    return cached_result

            # Step 1: Scrape the content
            scraper = await self._get_scraper(request)
            scraping_result = await scraper.scrape(
                url,
                mode=ScrapingMode.DYNAMIC
                if request.handle_javascript
                else ScrapingMode.STATIC,
            )

            if not scraping_result.success:
                return ExtractionResult(
                    id=result_id,
                    url=url,
                    status=ExtractionStatus.FAILED,
                    error_message=f"Scraping failed: {scraping_result.error_message}",
                    processing_time=time.time() - start_time,
                )

            # Step 2: Parse schema
            try:
                schema = ExtractionSchema(**request.schema)
                validator = SchemaValidator(schema)
            except Exception as e:
                return ExtractionResult(
                    id=result_id,
                    url=url,
                    status=ExtractionStatus.FAILED,
                    error_message=f"Invalid schema: {str(e)}",
                    processing_time=time.time() - start_time,
                )

            # Step 3: Prepare LLM request
            llm_prompt = self._build_extraction_prompt(schema, scraping_result.content)

            # Apply token compression if enabled
            if request.enable_compression:
                llm_prompt = self.token_compressor.compress(llm_prompt)

            llm_request = LLMRequest(
                prompt=llm_prompt,
                system_prompt="You are an expert data extraction assistant. Extract structured data from web content according to the provided schema. Return only valid JSON.",
                max_tokens=4000,
                temperature=0.1,
                json_mode=True,
            )

            # Step 4: Get LLM response
            provider_strategy = self._get_provider_strategy(request)
            llm_response = await self.provider_manager.generate(
                llm_request,
                preferred_provider=request.preferred_provider,
                strategy=provider_strategy,
            )

            if not llm_response.success:
                return ExtractionResult(
                    id=result_id,
                    url=url,
                    status=ExtractionStatus.FAILED,
                    error_message=f"LLM processing failed: {llm_response.error_message}",
                    processing_time=time.time() - start_time,
                    provider_used=llm_response.provider,
                    model_used=llm_response.model,
                )

            # Step 5: Parse and validate extracted data
            try:
                extracted_data = json.loads(llm_response.content)
                validation_result = validator.validate(extracted_data)

                result = ExtractionResult(
                    id=result_id,
                    url=url,
                    status=ExtractionStatus.COMPLETED
                    if validation_result["valid"]
                    else ExtractionStatus.FAILED,
                    data=validation_result["data"],
                    raw_content=scraping_result.content
                    if request.include_raw_content
                    else None,
                    metadata=scraping_result.metadata
                    if request.include_metadata
                    else None,
                    validation_errors=validation_result["errors"],
                    provider_used=llm_response.provider,
                    model_used=llm_response.model,
                    tokens_used=llm_response.tokens_used,
                    cost_estimate=llm_response.cost_estimate,
                    processing_time=time.time() - start_time,
                    confidence_score=self._calculate_confidence_score(
                        validation_result
                    ),
                )

                # Cache successful results
                if (
                    request.enable_caching
                    and result.status == ExtractionStatus.COMPLETED
                ):
                    await self.cache_manager.set(url, request.schema, result)

                return result

            except json.JSONDecodeError as e:
                return ExtractionResult(
                    id=result_id,
                    url=url,
                    status=ExtractionStatus.FAILED,
                    error_message=f"Invalid JSON response: {str(e)}",
                    processing_time=time.time() - start_time,
                    provider_used=llm_response.provider,
                    model_used=llm_response.model,
                    tokens_used=llm_response.tokens_used,
                    cost_estimate=llm_response.cost_estimate,
                )

        except Exception as e:
            logger.error("Extraction failed", url=url, error=str(e))
            return ExtractionResult(
                id=result_id,
                url=url,
                status=ExtractionStatus.FAILED,
                error_message=f"Unexpected error: {str(e)}",
                processing_time=time.time() - start_time,
            )

    def _build_extraction_prompt(self, schema: ExtractionSchema, content: str) -> str:
        """Build the extraction prompt for LLM"""
        prompt = schema.to_llm_prompt()
        prompt += f"\n\nWebpage content to extract from:\n\n{content}"
        return prompt

    def _get_provider_strategy(self, request: ExtractionRequest) -> ProviderStrategy:
        """Determine provider selection strategy"""
        # Could be made configurable per request
        return ProviderStrategy.COST_OPTIMIZED

    async def _get_scraper(self, request: ExtractionRequest) -> PlaywrightScraper:
        """Get or create a scraper instance"""
        scraper_key = f"{request.headless}_{request.timeout}"

        if scraper_key not in self._scrapers:
            config = BrowserConfig(
                headless=request.headless,
                timeout=request.timeout,
                wait_for_selector=request.wait_for_selector,
            )
            self._scrapers[scraper_key] = PlaywrightScraper(config)

        return self._scrapers[scraper_key]

    def _calculate_confidence_score(self, validation_result: Dict[str, Any]) -> float:
        """Calculate confidence score based on validation results"""
        if not validation_result["valid"]:
            return 0.0

        data = validation_result["data"]
        if not data:
            return 0.0

        # Simple scoring based on field completeness
        total_fields = len(data)
        populated_fields = sum(
            1 for value in data.values() if value is not None and value != ""
        )

        if total_fields == 0:
            return 0.0

        return min(populated_fields / total_fields, 1.0)

    async def cleanup(self):
        """Clean up resources"""
        for scraper in self._scrapers.values():
            await scraper.cleanup()
        self._scrapers.clear()

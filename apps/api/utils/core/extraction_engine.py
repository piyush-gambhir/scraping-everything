import asyncio
import time
import json
import re
from typing import Dict, Any, List, Optional
from urllib.parse import urljoin
import structlog

from utils.models.schema import ExtractionSchema, FieldType, SchemaValidator
from utils.models.extraction import (
    ExtractionRequest,
    ExtractionResult,
    ExtractionStatus,
)
from utils.llm_providers.provider_manager import ProviderManager, ProviderStrategy
from utils.llm_providers.base import LLMRequest
from scrapers.playwright_scraper import PlaywrightScraper
from scrapers.base_scraper import BrowserConfig, ScrapingMode, ScrapingResult
from utils.playwright._async.shared_browser import SharedBrowser
from utils.compression import TokenCompressor
from utils.caching import CacheManager
from helpers.sitemaps.robots import extract_sitemaps_from_robots, is_allowed_by_robots
from app.config import settings

logger = structlog.get_logger()

# Page text sent to the LLM is limited to the first MAX_CHUNKS chunks (400,000
# characters). At about 4 characters per token that is 100,000 tokens. A 128k-token
# context (gpt-4o-mini) minus max_tokens=4000 for the answer leaves 124,000, so
# 24,000 stay free for the prompts, the schema and text that needs more tokens.
MAX_CHUNK_CHARS = 40_000
MAX_CHUNKS = 10


def parse_llm_json(content: str) -> Any:
    """Parse a JSON answer, also inside a ``` block, as Claude and Gemini often send it"""
    text = content.strip()
    if not text.startswith(("{", "[")):
        block = re.search(r"```(?:json)?\s*(.*)```", text, re.DOTALL | re.IGNORECASE)
        text = block[1] if block else text

    def reject(constant: str):
        raise ValueError(f"{constant} is not valid JSON")

    return json.loads(text, parse_constant=reject)


def parse_llm_object(content: str) -> Dict[str, Any]:
    data = parse_llm_json(content)
    if not isinstance(data, dict):
        raise ValueError("expected an object with the fields of the schema")
    return data


class ExtractionEngine:
    def __init__(self):
        self.provider_manager = ProviderManager()
        self.token_compressor = TokenCompressor()
        self.cache_manager = CacheManager()
        # Chromium only starts when a page is opened, and stops when idle.
        self._browsers = {
            headless: SharedBrowser(headless=headless) for headless in (True, False)
        }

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

        if request.use_provider_bulk and len(request.urls) >= request.bulk_min_urls:
            return await self._extract_batch_with_provider_bulk(request)

        semaphore = asyncio.Semaphore(5)

        async def process_with_semaphore(url: str) -> ExtractionResult:
            async with semaphore:
                return await self._process_url(url, request)

        tasks = [process_with_semaphore(url) for url in request.urls]
        results = await asyncio.gather(*tasks, return_exceptions=True)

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
            if getattr(settings, "respect_robots", True):
                if not await is_allowed_by_robots(url):
                    return self._blocked_result(
                        result_id, url, time.time() - start_time
                    )

            use_cache = self._can_use_cache(request)
            if use_cache:
                cached_result = await self.cache_manager.get(url, request.schema)
                if cached_result:
                    logger.info("Cache hit", url=url)
                    return cached_result.model_copy(
                        update={
                            "id": result_id,
                            "tokens_used": 0,
                            "cost_estimate": 0.0,
                            "processing_time": time.time() - start_time,
                        }
                    )

            scraper = await self._get_scraper(request)
            options: Dict[str, Any] = {}
            if request.handle_infinite_scroll:
                options["infinite_scroll"] = True
                options["scroll_limit"] = request.scroll_limit
            if request.handle_pagination:
                options["handle_pagination"] = True
                options["max_pages"] = request.max_pages
            if request.dropdown_selectors:
                options["dropdown_selectors"] = request.dropdown_selectors
            options["close_modals"] = request.close_modals

            scraping_result = await scraper.scrape(
                url,
                mode=ScrapingMode.DYNAMIC
                if request.handle_javascript
                else ScrapingMode.STATIC,
                **options,
            )

            if not scraping_result.success:
                return ExtractionResult(
                    id=result_id,
                    url=url,
                    status=ExtractionStatus.FAILED,
                    error_message=f"Scraping failed: {scraping_result.error_message}",
                    processing_time=time.time() - start_time,
                )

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

            llm_prompt = self._build_extraction_prompt(
                schema,
                self._content_for_llm(
                    schema, url, scraping_result.content, scraping_result.metadata, request
                ),
            )

            llm_request = LLMRequest(
                prompt=llm_prompt,
                system_prompt="You are an expert data extraction assistant. Extract structured data from web content according to the provided schema. Return only valid JSON.",
                max_tokens=4000,
                temperature=0.1,
                json_mode=True,
            )

            provider_strategy = self._get_provider_strategy(request)
            llm_response = await self.provider_manager.generate_with_failover(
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

            try:
                extracted_data = parse_llm_object(llm_response.content)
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

                if result.status == ExtractionStatus.COMPLETED:
                    try:
                        if request.summarize:
                            summary_req = LLMRequest(
                                prompt=f"Summarize the following content in 3-5 bullet points.\n\n{scraping_result.content[:5000]}",
                                system_prompt="You are a world-class summarization assistant.",
                                max_tokens=256,
                                temperature=0.2,
                                json_mode=False,
                            )
                            summary_resp = await self.provider_manager.generate(
                                summary_req
                            )
                            if summary_resp.success:
                                result.summary = summary_resp.content
                        if request.extract_entities:
                            entities_req = LLMRequest(
                                prompt=(
                                    "Extract the unique named entities (people, organizations, places)\n"
                                    'from the following content. Return only JSON: {"entities": ["name", ...]}\n\n'
                                    f"{scraping_result.content[:4000]}"
                                ),
                                system_prompt="You are an expert NER assistant.",
                                max_tokens=200,
                                temperature=0.0,
                                json_mode=True,
                            )
                            entities_resp = await self.provider_manager.generate(
                                entities_req
                            )
                            if entities_resp.success:
                                try:
                                    # JSON mode only allows objects, other models may send a list.
                                    entities = parse_llm_json(entities_resp.content)
                                    if isinstance(entities, dict):
                                        entities = entities["entities"]
                                    result.entities = [
                                        e for e in entities if isinstance(e, str)
                                    ]
                                except Exception:
                                    pass
                    except Exception:
                        pass

                if use_cache and result.status == ExtractionStatus.COMPLETED:
                    await self.cache_manager.set(url, request.schema, result)

                return result

            except ValueError as e:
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

    def _blocked_result(
        self, result_id: str, url: str, processing_time: float = 0.0
    ) -> ExtractionResult:
        return ExtractionResult(
            id=result_id,
            url=url,
            status=ExtractionStatus.FAILED,
            error_message="Blocked by robots.txt",
            processing_time=processing_time,
        )

    async def _blocked_by_robots(self, request: ExtractionRequest) -> set[str]:
        """The URLs of a request that robots.txt does not allow"""
        if not getattr(settings, "respect_robots", True):
            return set()
        urls = list(dict.fromkeys(request.urls))
        allowed = await asyncio.gather(*[is_allowed_by_robots(url) for url in urls])
        return {url for url, is_allowed in zip(urls, allowed) if not is_allowed}

    def _build_extraction_prompt(self, schema: ExtractionSchema, content: str) -> str:
        """Build the extraction prompt for LLM"""
        return (
            f"{schema.to_llm_prompt()}\n\nWebpage content to extract from:\n\n{content}"
        )

    def _content_for_llm(
        self,
        schema: ExtractionSchema,
        url: str,
        content: str,
        metadata: Dict[str, Any],
        request: ExtractionRequest,
    ) -> str:
        """The page text for the prompt, and its links if the schema asks for a URL.

        Compression only removes text that carries no data. It must not shorten words:
        the values in the answer are copied from this text.
        """
        content = self._limit_content(content)
        if request.enable_compression:
            content = self.token_compressor.clean_text(content)

        def wants_url(fields) -> bool:
            return any(
                FieldType.URL in (field.type, field.array_item_type)
                or wants_url(field.nested_fields or [])
                for field in fields
            )

        if wants_url(schema.fields):
            # The text of a page has no addresses, only the metadata has some of them.
            for title, key, address, label in (
                ("Links", "links", "href", "text"),
                ("Images", "images", "src", "alt"),
            ):
                lines = [
                    f"- {' '.join(item.get(label, '').split())}: {urljoin(url, item[address])}"
                    for item in metadata.get(key, [])
                    if item.get(address) and not item[address].startswith("data:")
                ]
                if lines:
                    content += f"\n\n{title} on the page:\n" + "\n".join(lines)
        return content

    def _limit_content(self, content: str) -> str:
        """Keep the start of the page, up to MAX_CHUNKS chunks of MAX_CHUNK_CHARS."""
        if len(content) <= MAX_CHUNK_CHARS * MAX_CHUNKS:
            return content
        return "".join(self._chunk_content(content, MAX_CHUNK_CHARS)[:MAX_CHUNKS])

    def _chunk_content(self, content: str, max_chars: int) -> list[str]:
        """Split content into chunks of at most max_chars; joining them restores it.

        Cuts after a blank line if possible, else after a line break, else mid-line.
        Only breaks in the last tenth of a chunk count, so chunks stay nearly full.
        """
        chunks: list[str] = []
        start = 0
        while len(content) - start > max_chars:
            end = start + max_chars
            for separator in ("\n\n", "\n"):
                found = content.rfind(separator, start + max_chars * 9 // 10, end)
                if found != -1:
                    end = found + len(separator)
                    break
            chunks.append(content[start:end])
            start = end
        chunks.append(content[start:])
        return chunks

    def _get_provider_strategy(self, request: ExtractionRequest) -> ProviderStrategy:
        """Determine provider selection strategy"""
        return ProviderStrategy.COST_OPTIMIZED

    # The cache key is only the URL and the schema, and callers share the cache. A request
    # that sets any field not listed here (cookies, summarize, ...) does not use the cache.
    CACHE_NEUTRAL_FIELDS = {
        "id",
        "urls",
        "schema",
        "mode",
        "max_retries",
        "timeout",
        "webhook_url",
        "enable_caching",
        "use_provider_bulk",
        "bulk_min_urls",
        "created_at",
    }

    def _can_use_cache(self, request: ExtractionRequest) -> bool:
        """Only requests with default options may share cached results"""
        return request.enable_caching and not request.model_dump(
            exclude=self.CACHE_NEUTRAL_FIELDS, exclude_defaults=True
        )

    async def _get_scraper(self, request: ExtractionRequest) -> PlaywrightScraper:
        """A scraper with the options of this request, on the shared browser"""
        config = BrowserConfig(
            headless=request.headless,
            timeout=request.timeout,
            wait_for_selector=request.wait_for_selector,
            user_agent=request.user_agent,
            extra_headers=request.extra_headers or {},
            cookies=request.cookies or [],
            device=request.device,
            proxy_url=request.proxy_url,
        )
        return PlaywrightScraper(config, self._browsers[request.headless])

    async def _extract_batch_with_provider_bulk(
        self, request: ExtractionRequest
    ) -> List[ExtractionResult]:
        """Attempt provider-side bulk generation to reduce costs for large batches.

        Current implementation still operates per-URL scraping, but combines
        LLM generations when possible via provider.generate_batch(...).
        """
        blocked = await self._blocked_by_robots(request)
        if blocked:
            urls = [url for url in request.urls if url not in blocked]
            results = await self.extract_batch(request.model_copy(update={"urls": urls}))
            rest = iter(results)
            return [
                self._blocked_result(f"{request.id}_{hash(url)}", url)
                if url in blocked
                else next(rest)
                for url in request.urls
            ]

        semaphore = asyncio.Semaphore(5)

        async def scrape_only(url: str) -> tuple[str, ScrapingResult]:
            async with semaphore:
                scraper = await self._get_scraper(request)
                sr = await scraper.scrape(
                    url,
                    mode=ScrapingMode.DYNAMIC
                    if request.handle_javascript
                    else ScrapingMode.STATIC,
                )
                return url, sr

        scraped = await asyncio.gather(*[scrape_only(u) for u in request.urls])

        try:
            schema = ExtractionSchema(**request.schema)
            validator = SchemaValidator(schema)
        except Exception as e:
            return [
                ExtractionResult(
                    id=f"{request.id}_{i}",
                    url=url,
                    status=ExtractionStatus.FAILED,
                    error_message=f"Invalid schema: {str(e)}",
                )
                for i, (url, *_rest) in enumerate(scraped)
            ]

        # One result per URL. A page that did not load is not sent: the model would
        # make up data for it.
        results: List[Optional[ExtractionResult]] = []
        positions: List[int] = []
        llm_requests: List[LLMRequest] = []
        for i, (url, page) in enumerate(scraped):
            if not page.success:
                results.append(
                    ExtractionResult(
                        id=f"{request.id}_{hash(url)}",
                        url=url,
                        status=ExtractionStatus.FAILED,
                        error_message=f"Scraping failed: {page.error_message}",
                    )
                )
                continue
            results.append(None)
            positions.append(i)
            prompt = self._build_extraction_prompt(
                schema,
                self._content_for_llm(schema, url, page.content, page.metadata, request),
            )

            llm_requests.append(
                LLMRequest(
                    prompt=prompt,
                    system_prompt="You are an expert data extraction assistant. Extract structured data from web content according to the provided schema. Return only valid JSON.",
                    max_tokens=4000,
                    temperature=0.1,
                    json_mode=True,
                )
            )

        if not llm_requests:
            return results

        provider = self.provider_manager
        provider_strategy = self._get_provider_strategy(request)
        selected_provider = provider._select_provider(
            llm_requests[0], provider_strategy
        )
        if selected_provider is None:
            return await self.extract_batch(
                ExtractionRequest(**{**request.dict(), "use_provider_bulk": False})
            )

        responses = await selected_provider.generate_batch(llm_requests)

        for i, resp in zip(positions, responses):
            url = request.urls[i]
            rid = f"{request.id}_{hash(url)}"
            if not resp.success:
                results[i] = ExtractionResult(
                    id=rid,
                    url=url,
                    status=ExtractionStatus.FAILED,
                    error_message=f"LLM processing failed: {resp.error_message}",
                    provider_used=resp.provider,
                    model_used=resp.model,
                    tokens_used=resp.tokens_used,
                    cost_estimate=resp.cost_estimate,
                )
                continue

            try:
                extracted_data = parse_llm_object(resp.content)
                validation_result = validator.validate(extracted_data)
                results[i] = ExtractionResult(
                    id=rid,
                    url=url,
                    status=ExtractionStatus.COMPLETED
                    if validation_result["valid"]
                    else ExtractionStatus.FAILED,
                    data=validation_result["data"],
                    validation_errors=validation_result["errors"],
                    provider_used=resp.provider,
                    model_used=resp.model,
                    tokens_used=resp.tokens_used,
                    cost_estimate=resp.cost_estimate,
                )
            except Exception as e:
                results[i] = ExtractionResult(
                    id=rid,
                    url=url,
                    status=ExtractionStatus.FAILED,
                    error_message=f"Invalid JSON response: {str(e)}",
                    provider_used=resp.provider,
                    model_used=resp.model,
                    tokens_used=resp.tokens_used,
                    cost_estimate=resp.cost_estimate,
                )

        return results

    def _calculate_confidence_score(self, validation_result: Dict[str, Any]) -> float:
        """Calculate confidence score based on validation results"""
        if not validation_result["valid"]:
            return 0.0

        data = validation_result["data"]
        if not data:
            return 0.0

        total_fields = len(data)
        populated_fields = sum(
            1 for value in data.values() if value is not None and value != ""
        )

        if total_fields == 0:
            return 0.0

        return min(populated_fields / total_fields, 1.0)

    async def cleanup(self):
        """Clean up resources"""
        for browser in self._browsers.values():
            await browser.close()

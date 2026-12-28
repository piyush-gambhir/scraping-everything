import json
from fnmatch import fnmatchcase
from types import SimpleNamespace

import pytest
from redis.exceptions import ConnectionError as RedisConnectionError

import utils.core.extraction_engine as engine_module
from scrapers.base_scraper import ScrapingResult
from utils.llm_providers.base import LLMResponse
from utils.models.extraction import ExtractionRequest, ExtractionStatus

URL = "https://example.com/pan"

# One non-default value for every request field that keeps a request out of the cache.
OPTIONS = {
    "preferred_provider": "openai",
    "headless": False,
    "wait_for_selector": "#price",
    "handle_javascript": False,
    "take_screenshot": True,
    "device": "mobile",
    "user_agent": "bot",
    "extra_headers": {"Authorization": "Bearer alice"},
    "cookies": [{"name": "session", "value": "alice", "url": URL}],
    "proxy_url": "http://127.0.0.1:1",
    "handle_infinite_scroll": True,
    "scroll_limit": 9,
    "handle_pagination": True,
    "max_pages": 9,
    "dropdown_selectors": ["#size"],
    "close_modals": False,
    "summarize": True,
    "extract_entities": True,
    "include_metadata": False,
    "include_raw_content": True,
    "enable_compression": False,
}


class FakeRedis:
    def __init__(self):
        self.data = {}
        self.writes = 0
        self.down = False

    async def get(self, key):
        if self.down:
            raise RedisConnectionError("down")
        return self.data.get(key)

    async def setex(self, key, ttl, value):
        if self.down:
            raise RedisConnectionError("down")
        self.writes += 1
        self.data[key] = value.encode()

    async def delete(self, *keys):
        for key in keys:
            self.data.pop(key, None)

    async def scan_iter(self, match, count):
        for key in list(self.data):
            if fnmatchcase(key, match):
                yield key


class FakeScraper:
    def __init__(self, config, browser):
        self.config = config

    async def scrape(self, url, mode=None, **options):
        COUNTS.scrapes += 1
        return ScrapingResult(
            url=url,
            content=f"page for {self.config.cookies or 'everyone'}",
            metadata={"title": "Pan"},
            success=True,
            load_time=0,
            content_length=1,
        )


class FakeValidator:
    def __init__(self, schema):
        pass

    def validate(self, data):
        return {"valid": True, "data": data, "errors": []}


COUNTS = SimpleNamespace(scrapes=0, llm_calls=0)


@pytest.fixture
def make_engine(monkeypatch):
    COUNTS.scrapes = COUNTS.llm_calls = 0
    redis = FakeRedis()

    async def generate(request, *_, **__):
        COUNTS.llm_calls += 1
        return LLMResponse(
            content=json.dumps({"seen": request.prompt}),
            provider="openai",
            model="m",
            tokens_used=100,
            cost_estimate=0.5,
            processing_time=0.0,
            success=True,
        )

    monkeypatch.setattr(engine_module.settings, "respect_robots", False)
    monkeypatch.setattr(engine_module.settings, "enable_caching", True)
    monkeypatch.setattr(engine_module, "PlaywrightScraper", FakeScraper)
    monkeypatch.setattr(engine_module, "SchemaValidator", FakeValidator)

    def make():
        engine = engine_module.ExtractionEngine()
        engine.provider_manager.generate = generate
        engine._build_extraction_prompt = lambda schema, content: content
        engine.cache_manager.redis = redis
        engine.cache_manager._initialized = True
        return engine

    make.redis = redis
    return make


def _request(**options):
    schema = {"name": "s", "description": "d", "fields": []}
    return ExtractionRequest(urls=[URL], schema=schema, **options)


@pytest.mark.asyncio
async def test_identical_requests_scrape_and_pay_once(make_engine):
    engine = make_engine()
    requests = [_request(), _request(timeout=60, webhook_url="http://h"), _request()]
    first, *repeats = [await engine.extract_single(r) for r in requests]

    assert (COUNTS.scrapes, COUNTS.llm_calls, make_engine.redis.writes) == (1, 1, 1)
    assert (first.tokens_used, first.cost_estimate) == (100, 0.5)
    for request, result in zip(requests[1:], repeats):
        # A repeat is its own result and cost nothing; the rest is the first answer.
        assert result.id.startswith(request.id)
        assert (result.tokens_used, result.cost_estimate) == (0, 0.0)
        own = {"id", "tokens_used", "cost_estimate", "processing_time"}
        assert result.model_dump(exclude=own) == first.model_dump(exclude=own)


def test_every_request_field_is_cache_neutral_or_an_option():
    fields = set(ExtractionRequest.model_fields)
    neutral = engine_module.ExtractionEngine.CACHE_NEUTRAL_FIELDS
    assert fields == neutral | set(OPTIONS)


@pytest.mark.asyncio
@pytest.mark.parametrize("option", OPTIONS)
async def test_requests_with_options_neither_read_nor_fill_the_cache(
    make_engine, option
):
    special = _request(**{option: OPTIONS[option]})

    await make_engine().extract_single(special)
    assert make_engine.redis.writes == 0

    await make_engine().extract_single(_request())
    assert make_engine.redis.writes == 1

    await make_engine().extract_single(special)
    assert (COUNTS.scrapes, make_engine.redis.writes) == (3, 1)


@pytest.mark.asyncio
async def test_cookies_of_another_caller_are_not_used(make_engine):
    engine = make_engine()
    result = await engine.extract_single(_request(cookies=OPTIONS["cookies"]))
    assert "alice" in result.data["seen"]

    result = await engine.extract_single(_request())
    assert result.data == {"seen": "page for everyone"}


@pytest.mark.asyncio
async def test_entry_from_an_older_version_is_replaced(make_engine):
    engine, redis = make_engine(), make_engine.redis
    await engine.extract_single(_request())
    [(key, good)] = redis.data.items()
    redis.data[key] = good.replace(b'"completed"', b'"ExtractionStatus.COMPLETED"')

    result = await engine.extract_single(_request())

    assert result.status == ExtractionStatus.COMPLETED
    assert COUNTS.scrapes == 2
    assert b'"completed"' in redis.data[key]


@pytest.mark.asyncio
async def test_extraction_works_without_redis(make_engine):
    make_engine.redis.down = True
    for _ in range(2):
        result = await make_engine().extract_single(_request())
        assert result.status == ExtractionStatus.COMPLETED
    assert COUNTS.scrapes == 2


@pytest.mark.asyncio
async def test_invalidate_url_removes_all_its_schemas_only(make_engine):
    cache = make_engine().cache_manager
    for url in (URL, URL + "/next"):
        for name in ("a", "b"):
            key = cache._generate_cache_key(url, {"name": name})
            make_engine.redis.data[key] = url
    await cache.invalidate_url(URL)
    assert list(make_engine.redis.data.values()) == [URL + "/next"] * 2

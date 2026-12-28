"""Extraction through the API routes, with the real schema, prompt and OpenAI SDK.

The model is an HTTP server on localhost and page loading is replaced. Nothing else is.
"""

import asyncio
import csv
import io
import json
import threading
import zipfile
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from xml.etree import ElementTree

import pytest
from fastapi.testclient import TestClient
from test_job_storage import FakeRedis

import utils.core.extraction_engine as engine_module
from app.api import dependencies
from app.main import app
from scrapers.base_scraper import ScrapingResult
from utils.auth.rate_limiting import rate_limiter
from utils.llm_providers.openai_provider import OpenAIProvider
from utils.models.extraction import ExtractionRequest
from utils.models.schema import CommonSchemas, ExtractionSchema, SchemaValidator
from utils.monitoring.metrics import MetricsCollector
from utils.queue.job_manager import JobManager

URL = "https://shop.example/pans/1"
PAGE = "Return of the Class: a title for &quot;every&quot; Object\n\nPrice 12.50\nOnly 3 left"
METADATA = {
    "links": [{"href": "/buy?id=1", "text": "Buy\n now", "rel": []}],
    "images": [{"src": "https://cdn.example/a.png", "alt": "Pan", "title": ""}],
}

SCHEMA = {
    "name": "product",
    "description": "A product page",
    "fields": [
        {"name": "title", "type": "string", "description": "Product name"},
        {"name": "price", "type": "float", "description": "Price", "min_value": 0},
        {
            "name": "maker",
            "type": "object",
            "description": "Who makes it",
            "nested_fields": [
                {"name": "name", "type": "string", "description": "Name"},
                {
                    "name": "founded",
                    "type": "integer",
                    "description": "Year",
                    "required": False,
                },
            ],
        },
        {
            "name": "tags",
            "type": "array",
            "description": "Tags",
            "array_item_type": "string",
        },
        {
            "name": "reviews",
            "type": "array",
            "description": "Reviews",
            "required": False,
            "array_item_type": "object",
            "nested_fields": [
                {"name": "stars", "type": "integer", "description": "1 to 5", "max_value": 5}
            ],
        },
        {"name": "class", "type": "string", "description": "Class", "required": False},
        {
            "name": "currency",
            "type": "string",
            "description": "Currency",
            "default": "EUR",
        },
    ],
}
ANSWER = {
    "title": "Return of the Class",
    "price": 12.5,
    "maker": {"name": "Ada", "founded": None},
    "tags": ["iron", "26 cm"],
    "reviews": [{"stars": "5"}],
    "class": None,
}
DATA = {
    "title": "Return of the Class",
    "price": 12.5,
    "maker": {"name": "Ada"},
    "tags": ["iron", "26 cm"],
    "reviews": [{"stars": 5}],
    "currency": "EUR",
}


class FakeLLM(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self):
        super().__init__(("127.0.0.1", 0), _Handler)
        self.bodies = []
        self.answers = []

    @property
    def prompt(self):
        return self.bodies[0]["messages"][-1]["content"]


class _Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        llm = self.server
        llm.bodies.append(body)
        answers = llm.answers
        answer = answers.pop(0) if len(answers) > 1 else answers[0]
        reply = json.dumps(
            {
                "id": "c",
                "object": "chat.completion",
                "created": 0,
                "model": body["model"],
                "choices": [
                    {
                        "index": 0,
                        "finish_reason": "stop",
                        "message": {
                            "role": "assistant",
                            "content": answer
                            if isinstance(answer, str)
                            else json.dumps(answer),
                        },
                    }
                ],
                "usage": {"prompt_tokens": 90, "completion_tokens": 10, "total_tokens": 100},
            }
        ).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(reply)))
        self.end_headers()
        self.wfile.write(reply)

    def log_message(self, *_):
        pass


class FakeScraper:
    def __init__(self, config, browser):
        pass

    async def scrape(self, url, **_):
        if url.endswith("down"):
            return ScrapingResult(
                url=url,
                content="",
                metadata={},
                success=False,
                load_time=0,
                content_length=0,
                error_message="page is down",
            )
        return ScrapingResult(
            url=url,
            content=PAGE,
            metadata=METADATA,
            success=True,
            load_time=0,
            content_length=len(PAGE),
        )


@pytest.fixture(scope="module")
def metrics():
    # Prometheus allows each metric once per process, so the tests share one collector.
    with pytest.MonkeyPatch.context() as patch:
        patch.setattr(engine_module.settings, "enable_prometheus", False)
        return MetricsCollector()


@pytest.fixture
def llm(monkeypatch):
    server = FakeLLM()
    server.answers = [ANSWER]
    threading.Thread(target=server.serve_forever, daemon=True).start()
    monkeypatch.setenv("OPENAI_BASE_URL", f"http://127.0.0.1:{server.server_port}/v1")
    # Without this, counting tokens downloads the encoding.
    monkeypatch.setattr(OpenAIProvider, "get_token_count", lambda _, text: len(text) // 4)
    yield server
    server.shutdown()
    server.server_close()


@pytest.fixture
def client(monkeypatch, llm, metrics):
    for name in type(engine_module.settings).model_fields:
        if name.endswith("_api_key"):
            monkeypatch.setattr(engine_module.settings, name, None)
    monkeypatch.setattr(engine_module.settings, "openai_api_key", "local-test")
    monkeypatch.setattr(engine_module.settings, "respect_robots", False)
    monkeypatch.setattr(engine_module.settings, "enable_caching", False)
    monkeypatch.setattr(engine_module, "PlaywrightScraper", FakeScraper)
    rate_limiter.burst_tokens.clear()

    redis = FakeRedis()

    async def get_job_manager():
        if dependencies._job_manager is None:
            manager = dependencies._job_manager = JobManager()
            manager.redis = redis
            manager.extraction_engine = engine_module.ExtractionEngine()
            redis.manager = manager
        return dependencies._job_manager

    async def get_metrics():
        return metrics

    app.dependency_overrides[dependencies.get_job_manager] = get_job_manager
    app.dependency_overrides[dependencies.get_metrics_collector] = get_metrics
    dependencies._extraction_engine = dependencies._job_manager = None
    try:
        # raise_server_exceptions=False: a crash is a 500 here, as for a real client.
        yield TestClient(app, raise_server_exceptions=False)
    finally:
        app.dependency_overrides.clear()
        dependencies._extraction_engine = dependencies._job_manager = None


def _extract(client, schema=SCHEMA, **options):
    return client.post(
        "/api/v1/platform/extract", json={"urls": [URL], "schema": schema, **options}
    )


def test_extract_returns_the_data_of_the_schema(client, llm):
    response = _extract(client)

    assert response.status_code == 200, response.text
    result = response.json()
    assert (result["status"], result["validation_errors"]) == ("completed", [])
    assert result["data"] == DATA
    assert (result["provider_used"], result["tokens_used"]) == ("openai", 100)
    stats = client.get("/api/v1/platform/stats").json()
    assert stats["successful_extractions"] >= 1


@pytest.mark.parametrize("bulk", [False, True])
def test_prompt_keeps_field_names_and_page_words(client, llm, bulk):
    options = {"use_provider_bulk": bulk, "bulk_min_urls": 1}
    if bulk:
        request = ExtractionRequest(urls=[URL], schema=SCHEMA, **options)
        [result] = asyncio.run(engine_module.ExtractionEngine().extract_batch(request))
        assert result.data == DATA
    else:
        assert _extract(client, **options).json()["data"] == DATA

    assert 'Return of the Class: a title for "every" Object Price 12.50' in llm.prompt
    for line in (
        "- title (string) [REQUIRED]: Product name",
        "- maker (object) [REQUIRED]: Who makes it\n  - name (string)",
        "- tags (array of string)",
        "- reviews (array of object) [OPTIONAL]: Reviews\n  - stars (integer)",
        "- class (string) [OPTIONAL]",
    ):
        assert line in llm.prompt
    assert "Links on the page" not in llm.prompt


def test_addresses_are_sent_only_for_url_fields(client, llm):
    field = {"name": "photos", "type": "array", "description": "d", "array_item_type": "url"}
    llm.answers = [{"photos": ["https://cdn.example/a.png"]}]
    assert _extract(client, {**SCHEMA, "fields": [field]}).json()["status"] == "completed"
    assert "- Buy now: https://shop.example/buy?id=1" in llm.prompt
    assert "- Pan: https://cdn.example/a.png" in llm.prompt


@pytest.mark.parametrize(
    "wrap", ["```json\n{}\n```", "Here you go:\n```\n{}\n```\nAnything else?", " {}\n"]
)
def test_answer_in_a_code_block(client, llm, wrap):
    llm.answers = [wrap.replace("{}", json.dumps(ANSWER))]
    assert _extract(client).json()["data"] == DATA


@pytest.mark.parametrize(
    "answer", ["Sorry, no.", "[1, 2]", "", '{"price": NaN}', '{"price": 1', "null"]
)
def test_answer_that_is_not_an_object_is_a_failed_result(client, llm, answer):
    llm.answers = [answer]
    response = _extract(client)
    assert response.status_code == 200
    assert response.json()["status"] == "failed"
    assert "Invalid JSON response" in response.json()["error_message"]


@pytest.mark.parametrize(
    ("change", "reason"),
    [
        ({"title": None}, "None is not of type 'string'"),
        ({"price": -1}, "minimum"),
        ({"price": "cheap"}, "'cheap' is not of type 'number'"),
        ({"price": "Infinity"}, "'Infinity' is not of type 'number'"),
        ({"maker": {}}, "'name' is a required property"),
        ({"reviews": [{"stars": 9}]}, "maximum"),
        ({"tags": "iron"}, "is not of type 'array'"),
    ],
)
def test_broken_rule_is_reported_with_the_data(client, llm, change, reason):
    llm.answers = [{**ANSWER, **change}]
    result = _extract(client).json()
    assert result["status"] == "failed"
    assert reason in result["validation_errors"][0]
    assert result["data"]["tags"]


def test_bulk_honors_options_and_preferred_provider(client, llm, monkeypatch):
    llm.answers = [ANSWER, "- a pan", {"entities": ["Ada"]}]
    request = ExtractionRequest(
        urls=[URL], schema=SCHEMA, preferred_provider="openai",
        use_provider_bulk=True, bulk_min_urls=1, handle_pagination=True,
        dropdown_selectors=["#brand"], include_metadata=True,
        include_raw_content=True, summarize=True, extract_entities=True,
    )
    engine = engine_module.ExtractionEngine()
    scrape = FakeScraper.scrape
    seen = []

    async def capture(self, url, **options):
        seen.append(options)
        return await scrape(self, url, **options)

    monkeypatch.setattr(FakeScraper, "scrape", capture)
    monkeypatch.setattr(engine.provider_manager, "_select_provider", lambda *_: pytest.fail("ignored preference"))
    [result] = asyncio.run(engine.extract_batch(request))
    assert seen[0]["mode"] == engine_module.ScrapingMode.INTERACTIVE
    assert seen[0]["handle_pagination"] and seen[0]["dropdown_selectors"] == ["#brand"]
    assert result.raw_content == PAGE and result.metadata == METADATA
    assert (result.summary, result.entities) == ("- a pan", ["Ada"])


def test_summary_and_entities(client, llm):
    llm.answers = [ANSWER, "- a pan", {"entities": ["Ada", 7]}]
    result = _extract(client, summarize=True, extract_entities=True).json()
    assert (result["summary"], result["entities"]) == ("- a pan", ["Ada"])


@pytest.mark.parametrize("urls", [["down"], ["a", "down", "b"]])
def test_bulk_does_not_ask_the_model_about_pages_that_did_not_load(client, llm, urls):
    request = ExtractionRequest(
        urls=[f"{URL}/{url}" for url in urls],
        schema=SCHEMA,
        use_provider_bulk=True,
        bulk_min_urls=1,
    )
    results = asyncio.run(engine_module.ExtractionEngine().extract_batch(request))

    assert [r.url for r in results] == request.urls
    for url, result in zip(urls, results):
        if url == "down":
            assert result.error_message == "Scraping failed: page is down"
        else:
            assert result.data == DATA
    assert len(llm.bodies) == len(urls) - 1


FIELD = {"name": "a", "type": "string", "description": "d"}
BAD_SCHEMAS = [
    ({"name": "s", "description": "d", "fields": []}, "at least one field"),
    ({"name": "s", "fields": [FIELD]}, "description: Field required"),
    ({"name": "s", "description": "d", "fields": [{**FIELD, "type": "text"}]}, "fields.0.type"),
    ({"name": "s", "description": "d", "fields": ["a"]}, "fields.0"),
    ({"name": "s", "description": "d", "fields": [{**FIELD, "validation_regex": "("}]}, "regular"),
    (
        {
            "name": "s",
            "description": "d",
            "fields": [{**FIELD, "type": "object", "nested_fields": [{"name": "b"}]}],
        },
        "fields.0.nested_fields.0.type",
    ),
]


@pytest.mark.parametrize("path", ["extract", "extract/batch"])
@pytest.mark.parametrize(("schema", "reason"), BAD_SCHEMAS)
def test_invalid_schema_is_a_client_error(client, llm, path, schema, reason):
    response = client.post(
        f"/api/v1/platform/{path}", json={"urls": [URL], "schema": schema}
    )
    assert response.status_code == 400, response.text
    body = response.json()
    assert (body["success"], body["error"]["code"]) == (False, "INVALID_SCHEMA")
    assert reason in body["error"]["message"]
    assert llm.bodies == []


@pytest.mark.parametrize(
    "body",
    [
        {},
        {"urls": []},
        {"urls": URL},
        {"urls": ["not a url"]},
        {"urls": [URL]},
        {"urls": [URL], "schema": "x"},
        {"urls": [URL, URL], "schema": SCHEMA},
        {"urls": [URL], "schema": SCHEMA, "timeout": 1},
        {"urls": [URL], "schema": SCHEMA, "scroll_limit": "many"},
    ],
)
def test_invalid_request_is_a_client_error(client, body):
    response = client.post("/api/v1/platform/extract", json=body)
    assert response.status_code == 400, response.text
    assert response.json()["error"]["message"]


def test_batch_without_urls_is_a_client_error(client):
    body = {"urls": [], "schema": SCHEMA}
    response = client.post("/api/v1/platform/extract/batch", json=body)
    assert response.status_code == 400


def test_served_templates_can_be_sent_back(client, llm):
    templates = client.get("/api/v1/platform/schemas/templates").json()
    assert len(templates) == 3
    for template in templates.values():
        checked = client.post("/api/v1/platform/schemas/validate", json=template)
        assert checked.status_code == 200, checked.text
        assert _extract(client, template).status_code == 200


@pytest.mark.parametrize("path", ["extract/batch", "extract/bulk"])
def test_batch_job_runs_and_exports(client, llm, path):
    urls = [f"{URL}{i}" for i in range(7)]
    response = client.post(
        f"/api/v1/platform/{path}", json={"urls": urls, "schema": SCHEMA}
    )
    assert response.status_code == 200, response.text
    submitted = response.json()
    assert (submitted["status"], submitted["total_urls"]) == ("submitted", 7)

    asyncio.run(dependencies._job_manager._worker("w"))

    job = f"/api/v1/platform/jobs/{submitted['job_id']}"
    status = client.get(job).json()
    assert (status["status"], status["completed_urls"]) == ("completed", 7)
    results = client.get(f"{job}/results").json()
    assert [(r["url"], r["data"]) for r in results] == [(url, DATA) for url in urls]

    lines = client.get(f"{job}/results.ndjson").text.splitlines()
    assert [json.loads(line) for line in lines] == results
    rows = list(csv.DictReader(io.StringIO(client.get(f"{job}/results.csv").text)))
    assert json.loads(rows[6]["data.maker"]) == DATA["maker"]
    xml = ElementTree.fromstring(client.get(f"{job}/results.xml").content)
    assert json.loads(xml.find("item/data/tags").text) == DATA["tags"]
    archive = zipfile.ZipFile(io.BytesIO(client.get(f"{job}/results.zip").content))
    assert json.loads(archive.read("results.json")) == results
    assert len(archive.read("results.ndjson").splitlines()) == 7


@pytest.mark.parametrize(
    ("field_type", "value", "expected"),
    [
        ("string", " a ", "a"),
        ("string", 42, "42"),
        ("integer", "42", 42),
        ("integer", 4.0, 4.0),
        ("float", " 4.5 ", 4.5),
        ("boolean", "Yes", True),
        ("boolean", "false", False),
        ("boolean", 0, False),
        ("url", " https://a.example ", "https://a.example"),
    ],
)
def test_values_are_converted_only_without_loss(field_type, value, expected):
    schema = ExtractionSchema(
        name="s", description="d", fields=[{**FIELD, "type": field_type}]
    )
    assert SchemaValidator(schema).validate({"a": value}) == {
        "valid": True,
        "data": {"a": expected},
        "errors": [],
    }


@pytest.mark.parametrize(
    ("field_type", "value"),
    [("integer", 4.7), ("integer", "4.7"), ("boolean", "maybe"), ("string", True)],
)
def test_values_that_do_not_convert_are_errors(field_type, value):
    schema = ExtractionSchema(
        name="s", description="d", fields=[{**FIELD, "type": field_type}]
    )
    result = SchemaValidator(schema).validate({"a": value})
    assert (result["valid"], result["data"]) == (False, {"a": value})


def test_templates_build_a_validator():
    for make in ("ecommerce_product", "news_article", "job_listing"):
        assert SchemaValidator(getattr(CommonSchemas, make)()).json_schema["properties"]

"""Scrapes of many requests on one shared browser, on a clock that skips over waits."""

import asyncio
import random
import selectors

import pytest
from playwright.async_api import Error as PlaywrightError

from scrapers import playwright_scraper
from scrapers.base_scraper import BrowserConfig, ScrapingMode
from scrapers.playwright_scraper import PlaywrightScraper
from utils.core.extraction_engine import ExtractionEngine
from utils.models.extraction import ExtractionRequest
from utils.playwright._async import shared_browser
from utils.playwright._async.shared_browser import SharedBrowser

CLOSED = "Target page, context or browser has been closed"


class _Selector(selectors.DefaultSelector):
    """Skips over sleeps, and fails when nothing would ever wake the loop up."""

    skipped = 0.0

    def select(self, timeout=None):
        if timeout is None:
            raise AssertionError("a caller waits for ever")
        self.skipped += max(timeout, 0)
        return super().select(0)


class _Loop(asyncio.SelectorEventLoop):
    def __init__(self):
        self.fast = _Selector()
        super().__init__(self.fast)

    def time(self):
        return super().time() + self.fast.skipped


def _run(coroutine):
    with asyncio.Runner(loop_factory=_Loop) as runner:
        return runner.run(coroutine)


async def _hang():
    await asyncio.Event().wait()


class _World:
    """Counts what a real machine would be running. Also stands in for Playwright."""

    def __init__(self):
        self.mode = "ok"
        self.launches = []
        self.drivers = set()
        self.contexts = set()
        self.all_contexts = []
        self.frozen = False
        self.closed_under_pages = 0
        self.cleaning = False

    async def start(self):
        driver = _Driver(self)
        self.drivers.add(driver)
        await asyncio.sleep(0.2)
        return driver

    def kill(self, victim):
        for driver in list(self.drivers):
            driver.browser_dead = True
            if victim == "browser":
                driver.connected = False
            else:  # Playwright still reports the browser as connected
                driver.driver_dead = True
                self.drivers.discard(driver)
            self.drop_contexts(driver)

    def drop_contexts(self, driver):
        self.contexts = {c for c in self.contexts if c.driver is not driver}

    async def cleanup(self, browser):
        self.cleaning = True
        await browser.close()

    def assert_nothing_left(self):
        assert not self.drivers and not self.contexts


class _Driver:
    """One driver process, which is also its browser."""

    def __init__(self, world):
        self.world = world
        self.chromium = self
        self.connected = True
        self.driver_dead = self.browser_dead = False

    def check(self):
        if self.driver_dead or self.browser_dead:
            raise PlaywrightError(CLOSED)

    async def launch(self, **options):
        self.world.launches.append(options)
        mode = self.world.mode
        await asyncio.sleep(1)
        if mode == "fail" or self.driver_dead:
            raise PlaywrightError("no browser")
        if mode == "hang":
            await _hang()
        return self

    async def new_context(self, **options):
        await asyncio.sleep(0.05)
        self.check()
        if self.world.frozen:
            await _hang()
        if options.get("proxy") == {"server": "http://bad"}:
            raise PlaywrightError("Malformed proxy")
        return _Context(self, options)

    def is_connected(self):
        return self.connected

    async def close(self):
        if self.driver_dead:
            raise PlaywrightError(CLOSED)
        if self.world.frozen:
            await _hang()
        if not self.world.cleaning:
            self.world.closed_under_pages += sum(
                c.driver is self for c in self.world.contexts
            )
        self.browser_dead = True
        self.connected = False
        self.world.drop_contexts(self)

    async def stop(self):
        await asyncio.sleep(0.05)
        self.browser_dead = True
        self.connected = False
        self.world.drop_contexts(self)
        self.world.drivers.discard(self)


class _Context:
    def __init__(self, driver, options):
        self.driver = driver
        self.options = options
        self.cookies = []
        driver.world.contexts.add(self)
        driver.world.all_contexts.append(self)

    async def add_cookies(self, cookies):
        if any("value" not in cookie for cookie in cookies):
            raise PlaywrightError("cookies[0].value: expected string, got undefined")
        self.cookies = cookies

    async def new_page(self):
        await asyncio.sleep(0.05)
        self.driver.check()
        return _Page(self)

    async def close(self):
        if self.driver.world.frozen:
            await _hang()
        if self.driver.driver_dead:
            raise PlaywrightError(CLOSED)
        self.driver.world.contexts.discard(self)
        await asyncio.sleep(0.05)


class _Page:
    status = 200

    def __init__(self, context):
        self.context = context
        self.url = ""

    async def goto(self, url, timeout):
        self.url = url
        await asyncio.sleep(0.5)
        self.context.driver.check()
        if "refused" in url:
            raise PlaywrightError("net::ERR_CONNECTION_REFUSED")
        return self

    async def content(self):
        if "endless" in self.url:
            await _hang()
        return "<html><body><main>hello</main></body></html>"


@pytest.fixture(autouse=True)
def world(monkeypatch):
    # The loop cannot skip time while it waits for a real thread.
    async def to_thread(function, *args):
        return function(*args)

    world = _World()
    monkeypatch.setattr(shared_browser, "async_playwright", lambda: world)
    monkeypatch.setattr(playwright_scraper.asyncio, "to_thread", to_thread)
    return world


def _scrape(browser, path="", **config):
    scraper = PlaywrightScraper(BrowserConfig(**config), browser)
    return asyncio.ensure_future(
        scraper.scrape(f"http://site.test/{path}", ScrapingMode.STATIC)
    )


async def _scrape_all(browser, count=5):
    return await asyncio.gather(*[_scrape(browser) for _ in range(count)])


def test_cold_and_running_scrapes_share_one_browser(world):
    async def main():
        browser = SharedBrowser()
        cold = await _scrape_all(browser)
        warm = await _scrape_all(browser)
        assert all(r.success and r.content == "hello" for r in cold + warm)
        assert len(world.launches) == 1
        await world.cleanup(browser)
        world.assert_nothing_left()

    _run(main())


def test_nothing_of_one_request_reaches_another(world):
    """Requests differ in everything a page can see, and share the browser."""

    async def main():
        engine = ExtractionEngine()
        cookie = {"name": "session", "value": "alice", "url": "http://site.test"}
        requests = [
            {"cookies": [cookie], "extra_headers": {"Authorization": "alice"}},
            {},
            {"user_agent": "bot", "proxy_url": "http://bob:p%40ss@proxy:81"},
            {"device": "mobile", "wait_for_selector": "#price"},
        ]
        scrapers = [
            await engine._get_scraper(ExtractionRequest(urls=["u"], schema={}, **r))
            for r in requests
        ]
        assert [s.config.wait_for_selector for s in scrapers] == [None] * 3 + ["#price"]
        await asyncio.gather(*[s.scrape("u", ScrapingMode.STATIC) for s in scrapers])

        alice, plain, bob, mobile = world.all_contexts
        desktop = {"width": 1920, "height": 1080}
        assert alice.cookies == [cookie]
        assert alice.options == {
            "viewport": desktop,
            "extra_http_headers": {"Authorization": "alice"},
        }
        assert plain.cookies == bob.cookies == mobile.cookies == []
        assert plain.options == {"viewport": desktop, "extra_http_headers": {}}
        assert bob.options == plain.options | {
            "user_agent": "bot",
            "proxy": {
                "server": "http://proxy:81",
                "username": "bob",
                "password": "p@ss",
            },
        }
        assert mobile.options["is_mobile"] and "proxy" not in mobile.options
        assert len(world.launches) == 1
        await engine.cleanup()
        world.assert_nothing_left()

    _run(main())


def test_visible_browser_is_a_separate_one(world):
    async def main():
        engine = ExtractionEngine()
        for headless in (True, False, True):
            request = ExtractionRequest(urls=["u"], schema={}, headless=headless)
            await (await engine._get_scraper(request)).scrape("u", ScrapingMode.STATIC)
        assert [launch["headless"] for launch in world.launches] == [True, False]
        await engine.cleanup()
        world.assert_nothing_left()

    _run(main())


@pytest.mark.parametrize(
    ("config", "message"),
    [
        ({"cookies": [{"name": "a"}]}, "cookies[0].value"),
        ({"proxy_url": "bad"}, "Malformed proxy"),
    ],
)
def test_refused_options_do_not_cost_others_their_browser(world, config, message):
    async def main():
        browser = SharedBrowser()
        running = _scrape(browser)
        await asyncio.sleep(1.4)
        assert message in (await _scrape(browser, **config)).error_message
        assert (await running).success
        assert (await _scrape(browser)).success
        assert len(world.launches) == 1

        # Also when that request is the one that starts the browser.
        await world.cleanup(browser)
        browser = SharedBrowser()
        assert message in (await _scrape(browser, **config)).error_message
        assert (await _scrape(browser)).success
        assert len(world.launches) == 2
        await world.cleanup(browser)
        world.assert_nothing_left()

    _run(main())


@pytest.mark.parametrize("mode", ["fail", "hang"])
def test_bad_launch_reaches_every_caller_and_leaves_nothing(world, mode):
    async def main():
        browser = SharedBrowser()
        world.mode = mode
        assert not any(r.success for r in await _scrape_all(browser))
        await asyncio.sleep(30)
        world.assert_nothing_left()

        world.mode = "ok"
        assert (await _scrape(browser)).success
        await world.cleanup(browser)

    _run(main())


@pytest.mark.parametrize("victim", ["browser", "driver"])
def test_dead_browser_is_relaunched_once_for_all_callers(world, victim):
    async def main():
        browser = SharedBrowser()
        await _scrape(browser)
        world.kill(victim)
        assert all(r.success for r in await _scrape_all(browser))
        assert len(world.launches) == 2
        await world.cleanup(browser)
        world.assert_nothing_left()

    _run(main())


def test_endless_script_ends_only_its_own_scrape(world):
    async def main():
        browser = SharedBrowser()
        endless = _scrape(browser, "endless", timeout=30)
        await asyncio.sleep(5)
        assert (await _scrape(browser)).success
        result = await endless
        assert not result.success and "Page not done" in result.error_message
        assert result.load_time < 200
        assert not world.contexts and len(world.launches) == 1
        await world.cleanup(browser)

    _run(main())


@pytest.mark.parametrize("mode", ["ok", "fail", "hang"])
@pytest.mark.parametrize("delay", [None, 0, 0.1, 0.7, 1.22, 1.27, 1.5])
def test_cleanup_during_launch_or_scrape_leaves_nothing(world, mode, delay):
    async def main():
        browser = SharedBrowser()
        world.mode = mode
        scrapes = [_scrape(browser) for _ in range(5)]
        if delay is not None:
            await asyncio.sleep(delay)
        await world.cleanup(browser)
        await asyncio.gather(*scrapes)
        world.assert_nothing_left()

        assert "closed" in (await _scrape(browser)).error_message
        world.assert_nothing_left()

    _run(main())


@pytest.mark.parametrize("first_seed", range(0, 400, 100))
def test_random_schedules(monkeypatch, first_seed):
    async def main(world, rng):
        browser = SharedBrowser(max_pages=rng.choice([None, 2, 5]))
        scrapes, cleanup = [], None
        ever_frozen = False
        for _ in range(25):
            await asyncio.sleep(rng.choice([0, 0.01, 0.05, 0.3, 1, 61]))
            action = rng.random()
            if action < 0.5:
                scrapes.append(_scrape(browser, rng.choice(["", "", "refused"])))
            elif action < 0.55:
                scrapes.append(_scrape(browser, proxy_url="bad"))
            elif action < 0.7 and scrapes:
                rng.choice(scrapes).cancel()
            elif action < 0.82:
                world.kill(rng.choice(["browser", "driver"]))
            elif action < 0.86:
                world.frozen = not world.frozen
                ever_frozen = True
            elif action < 0.97:
                world.mode = rng.choice(["ok", "ok", "fail", "hang"])
            elif action > 0.98 and not cleanup:
                cleanup = asyncio.ensure_future(world.cleanup(browser))
        await asyncio.gather(*scrapes, return_exceptions=True)
        if not cleanup:
            world.mode = "ok"
            world.frozen = False
            await asyncio.sleep(200)
            world.assert_nothing_left()  # idle
            assert (await _scrape(browser)).success
            cleanup = asyncio.ensure_future(world.cleanup(browser))
        await cleanup
        world.assert_nothing_left()
        assert ever_frozen or not world.closed_under_pages

    for seed in range(first_seed, first_seed + 100):
        world = _World()
        monkeypatch.setattr(shared_browser, "async_playwright", lambda: world)
        try:
            _run(main(world, random.Random(seed)))
        except BaseException as error:
            error.add_note(f"seed {seed}")
            raise

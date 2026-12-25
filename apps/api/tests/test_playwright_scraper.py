import asyncio

import pytest

from scrapers import playwright_scraper
from scrapers.base_scraper import BrowserConfig, ScrapingMode
from scrapers.playwright_scraper import PlaywrightScraper


class _Response:
    status = 200


class _Page:
    def __init__(self, world):
        self.world = world

    async def goto(self, url, timeout):
        await asyncio.sleep(0)
        if self.world.goto_error:
            raise self.world.goto_error
        return _Response()

    async def content(self):
        return "<html><body><main>hello</main></body></html>"

    async def close(self):
        pass


class _Browser:
    """Stands in for one driver process, its browser and its context."""

    def __init__(self, world):
        self.world = world
        self.connected = True
        self.driver_dead = False
        self.context_closed = False
        self.new_page_error = None
        self.chromium = self

    def _check(self):
        if self.driver_dead or not self.connected or self.context_closed:
            raise RuntimeError("Target page, context or browser has been closed")

    async def launch(self, **options):
        self.world.launches += 1
        await asyncio.sleep(0.01)
        if self.world.launch_error:
            raise self.world.launch_error
        self.world.browsers.add(self)
        return self

    async def new_context(self, **options):
        return _Context(self)

    def is_connected(self):
        return self.connected

    async def close(self):
        self.world.browsers.discard(self)
        self._check_driver()
        self.connected = False

    def _check_driver(self):
        if self.driver_dead:
            raise RuntimeError("Target page, context or browser has been closed")

    async def stop(self):
        self.world.drivers.discard(self)


class _Context:
    def __init__(self, browser):
        self.browser = browser

    async def new_page(self):
        await asyncio.sleep(0)
        self.browser._check()
        if self.browser.new_page_error:
            raise self.browser.new_page_error
        return _Page(self.browser.world)

    async def cookies(self):
        await asyncio.sleep(0)
        self.browser._check()
        return []

    async def close(self):
        self.browser._check_driver()
        self.browser.context_closed = True


class _World:
    def __init__(self):
        self.launches = 0
        self.launch_error = None
        self.goto_error = None
        self.drivers = set()
        self.browsers = set()

    async def start(self):
        driver = _Browser(self)
        self.drivers.add(driver)
        await asyncio.sleep(0)
        return driver


@pytest.fixture
def world(monkeypatch):
    world = _World()
    monkeypatch.setattr(playwright_scraper, "async_playwright", lambda: world)
    return world


def _scrapes(scraper, count):
    return [
        scraper.scrape(f"http://site.test/{i}", ScrapingMode.STATIC)
        for i in range(count)
    ]


@pytest.mark.asyncio
async def test_concurrent_first_scrapes_launch_one_browser(world):
    scraper = PlaywrightScraper(BrowserConfig())

    results = await asyncio.gather(*_scrapes(scraper, 5))

    assert all(r.success for r in results)
    assert world.launches == 1

    await scraper.cleanup()
    assert not world.drivers and not world.browsers


@pytest.mark.asyncio
async def test_failed_launch_is_shared_and_stops_the_driver(world):
    scraper = PlaywrightScraper(BrowserConfig())
    world.launch_error = RuntimeError("no browser")

    results = await asyncio.gather(*_scrapes(scraper, 5), return_exceptions=True)

    assert [str(r) for r in results] == ["no browser"] * 5
    assert world.launches == 1
    assert not world.drivers

    world.launch_error = None
    assert (await _scrapes(scraper, 1)[0]).success


@pytest.mark.asyncio
@pytest.mark.parametrize("victim", ["browser", "driver"])
async def test_dead_browser_is_relaunched_once_for_all_callers(world, victim):
    scraper = PlaywrightScraper(BrowserConfig())
    await _scrapes(scraper, 1)[0]
    if victim == "browser":
        scraper.browser.connected = False
    else:
        scraper.browser.driver_dead = True

    results = await asyncio.gather(*_scrapes(scraper, 5))

    assert all(r.success for r in results)
    assert world.launches == 2
    assert len(world.drivers) == len(world.browsers) == 1


@pytest.mark.asyncio
async def test_errors_from_a_live_browser_do_not_relaunch_it(world):
    scraper = PlaywrightScraper(BrowserConfig())
    await _scrapes(scraper, 1)[0]

    world.goto_error = RuntimeError("net::ERR_CONNECTION_REFUSED")
    refused = await _scrapes(scraper, 1)[0]
    scraper.browser.new_page_error = RuntimeError("page crashed")
    crashed = await _scrapes(scraper, 1)[0]

    assert refused.error_message == "net::ERR_CONNECTION_REFUSED"
    assert crashed.error_message == "page crashed"
    assert world.launches == 1


@pytest.mark.asyncio
@pytest.mark.parametrize("ticks", range(8))
async def test_cleanup_during_launch_leaves_nothing_running(world, ticks):
    scraper = PlaywrightScraper(BrowserConfig())
    scrapes = [asyncio.create_task(s) for s in _scrapes(scraper, 5)]
    for _ in range(ticks):
        await asyncio.sleep(0)

    await scraper.cleanup()
    await asyncio.gather(*scrapes, return_exceptions=True)

    # With no ticks the scrapes had not begun, so they are ordinary later calls.
    if ticks == 0:
        await scraper.cleanup()
    assert not world.drivers and not world.browsers


@pytest.mark.asyncio
async def test_cancelled_caller_does_not_abort_the_shared_launch(world):
    scraper = PlaywrightScraper(BrowserConfig())
    first, second = [asyncio.create_task(s) for s in _scrapes(scraper, 2)]
    await asyncio.sleep(0.005)

    first.cancel()

    assert (await second).success
    assert first.cancelled()
    assert world.launches == 1

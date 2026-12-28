from __future__ import annotations

from typing import Optional
from playwright.async_api import Page

from .._sync.element import (
    click_element as click_element,
    extract_text as extract_text,
    fill_form_field as fill_form_field,
    wait_for_element as wait_for_element,
)


async def wait_visible(
    page: Page, selector: str, timeout: Optional[int] = None
) -> None:
    """Wait until element is visible using locator API (auto-wait).

    This follows Playwright's best practices to rely on auto-waiting and locators.
    See: https://playwright.dev/docs/intro
    """
    await page.locator(selector).wait_for(state="visible", timeout=timeout)


async def safe_click(
    page: Page,
    selector: str,
    timeout: Optional[int] = None,
    trial: bool = False,
) -> None:
    """Click an element with auto-wait, visibility, and optional trial mode."""
    locator = page.locator(selector)
    await locator.wait_for(state="visible", timeout=timeout)
    await locator.click(timeout=timeout, trial=trial)


async def fill_field(
    page: Page,
    selector: str,
    value: str,
    clear: bool = True,
    timeout: Optional[int] = None,
) -> None:
    """Fill a field; optionally clear first (uses locator API)."""
    locator = page.locator(selector)
    await locator.wait_for(state="visible", timeout=timeout)
    if clear:
        await locator.fill("", timeout=timeout)
    await locator.fill(value, timeout=timeout)


async def get_text(page: Page, selector: str, timeout: Optional[int] = None) -> str:
    """Get inner text safely using locators with visibility wait."""
    locator = page.locator(selector)
    await locator.wait_for(state="visible", timeout=timeout)
    return await locator.inner_text()

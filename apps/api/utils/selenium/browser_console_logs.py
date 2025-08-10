from __future__ import annotations


def get_browser_logs(driver):
    """
    Retrieve browser console logs from a Selenium WebDriver instance.

    Args:
        driver: The Selenium WebDriver instance.

    Returns:
        list: A list of browser console log entries.
    """
    return driver.get_log("browser")

from __future__ import annotations


def take_full_page_screenshot(driver, file_name: str = "full_screenshot.png"):
    """Take a full page screenshot by resizing to the full scrollHeight."""
    total_height = driver.execute_script("return document.body.scrollHeight")
    driver.set_window_size(1920, total_height)
    driver.save_screenshot(file_name)

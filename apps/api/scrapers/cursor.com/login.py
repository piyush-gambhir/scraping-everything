import asyncio
import os
from typing import Tuple, Optional

from utils.playwright.AsyncPlaywrightManager import PlaywrightUtils


async def login(url: str, email: str, password: str) -> PlaywrightUtils:
    """
    Login to the specified URL and return PlaywrightUtils instance for further use.

    Returns:
        PlaywrightUtils instance to allow continued use
    """
    try:
        pw = PlaywrightUtils(browser_type="firefox", headless=False, timeout=30000)

        await pw.launch()
        await pw.new_page("main")

        await pw.navigate(url, page="main")

        print("Looking for sign in button...")
        await pw.click('a[href="/api/auth/login"]', page="main")

        print("Filling email...")
        await pw.fill('input[name="email"]', email, page="main")

        print("Clicking continue...")
        await pw.click('button[type="submit"]', page="main")

        print("Filling password...")
        await pw.fill('input[name="password"]', password, page="main")

        print("Submitting login...")
        await pw.click('button[name="intent"][value="password"]', page="main")

        print("Verifying login success...")
        await asyncio.sleep(2)

        print("Login completed successfully!")
        return pw

    except Exception as e:
        print(f"Login failed with error: {str(e)}")
        if "pw" in locals():
            await pw.close()
        raise


async def scrape_after_login(pw: PlaywrightUtils):
    """
    Example function to perform scraping after successful login
    """
    try:
        print("Starting scraping...")

        title = await pw.get_title(page="main")
        print(f"Page title: {title}")


    except Exception as e:
        print(f"Scraping failed: {str(e)}")
        raise


async def main():
    """
    Main function to orchestrate login and scraping
    """
    url = "https://www.cursor.com/"
    email = os.getenv("LOGIN_EMAIL", "your-email@example.com")
    password = os.getenv("LOGIN_PASSWORD", "your-password")

    if email == "your-email@example.com" or password == "your-password":
        print("Please set LOGIN_EMAIL and LOGIN_PASSWORD environment variables")
        return

    pw = None
    try:
        pw = await login(url, email, password)

        await scrape_after_login(pw)

    except Exception as e:
        print(f"Script failed: {str(e)}")
    finally:
        if pw:
            await pw.close()
            print("Browser closed.")


if __name__ == "__main__":
    asyncio.run(main())

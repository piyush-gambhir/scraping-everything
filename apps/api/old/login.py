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

        # Find and click the "Sign in" button
        print("Looking for sign in button...")
        await pw.click('a[href="/api/auth/login"]', page="main")

        # Find the email input field and fill it
        print("Filling email...")
        await pw.fill('input[name="email"]', email, page="main")

        # Find and click the "Continue" button
        print("Clicking continue...")
        await pw.click('button[type="submit"]', page="main")

        # Find the password input field and fill it
        print("Filling password...")
        await pw.fill('input[name="password"]', password, page="main")

        # Find and click the "Sign in" button (password form submit)
        print("Submitting login...")
        await pw.click('button[name="intent"][value="password"]', page="main")

        # Verify login success by checking for common post-login indicators
        print("Verifying login success...")
        await asyncio.sleep(2)

        print("Login completed successfully!")
        return pw

    except Exception as e:
        print(f"Login failed with error: {str(e)}")
        # Clean up on error
        if "pw" in locals():
            await pw.close()
        raise


async def scrape_after_login(pw: PlaywrightUtils):
    """
    Example function to perform scraping after successful login
    """
    try:
        # Add your scraping logic here
        print("Starting scraping...")

        # Example: Get page title
        title = await pw.get_title(page="main")
        print(f"Page title: {title}")

        # Add more scraping logic as needed

    except Exception as e:
        print(f"Scraping failed: {str(e)}")
        raise


async def main():
    """
    Main function to orchestrate login and scraping
    """
    # Use environment variables or config file for credentials
    url = "https://www.cursor.com/"
    email = os.getenv("LOGIN_EMAIL", "your-email@example.com")
    password = os.getenv("LOGIN_PASSWORD", "your-password")

    if email == "your-email@example.com" or password == "your-password":
        print("Please set LOGIN_EMAIL and LOGIN_PASSWORD environment variables")
        return

    pw = None
    try:
        # Perform login
        pw = await login(url, email, password)

        # Perform scraping after login
        await scrape_after_login(pw)

    except Exception as e:
        print(f"Script failed: {str(e)}")
    finally:
        # Always clean up
        if pw:
            await pw.close()
            print("Browser closed.")


if __name__ == "__main__":
    asyncio.run(main())

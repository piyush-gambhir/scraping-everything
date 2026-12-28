import asyncio
import re
from datetime import datetime
from typing import Dict, Any, Optional
from bs4 import BeautifulSoup

from utils.logger import setup_logger
from utils.playwright._async.browser import launch_browser
from utils.playwright._async.navigation import navigate_to_url
from utils.playwright._async.html import get_html_content

logger = setup_logger(__name__)


def extract_numeric_value(text: str) -> Optional[int]:
    """Extract numeric value from text, handling commas and 'k' notation"""
    if not text:
        return None

    clean_text = re.sub(r"[,\s]", "", text.strip())

    if "k" in clean_text.lower():
        try:
            number = float(clean_text.lower().replace("k", ""))
            return int(number * 1000)
        except ValueError:
            pass

    number_match = re.search(r"(\d+)", clean_text)
    if number_match:
        return int(number_match.group(1))

    return None


def extract_usage_metrics(soup: BeautifulSoup) -> Dict[str, Any]:
    """Extract usage metrics from the dashboard"""
    metrics = {}

    try:
        text_content = soup.get_text()

        usage_match = re.search(r"(\d+)\s*/\s*(\d+)", text_content)
        if usage_match:
            used = int(usage_match.group(1))
            total = int(usage_match.group(2))
            percentage = round((used / total) * 100, 2) if total > 0 else 0

            metrics["included_requests"] = {
                "used": used,
                "total": total,
                "percentage": percentage,
            }

        if "Usage-Based Spend" in text_content:
            spend_section = re.search(
                r"Usage-Based Spend.*?Off", text_content, re.DOTALL | re.IGNORECASE
            )
            if spend_section:
                metrics["usage_based_spend"] = "Off"

    except Exception as e:
        logger.error(f"Error extracting usage metrics: {str(e)}")

    return metrics


def extract_analytics_metrics(soup: BeautifulSoup) -> Dict[str, Any]:
    """Extract analytics metrics from the dashboard"""
    metrics = {}

    try:
        text_content = soup.get_text()

        lines_match = re.search(r"([\d,]+)\s*Lines of Agent Edits", text_content)
        if lines_match:
            value = extract_numeric_value(lines_match.group(1))
            if value is not None:
                metrics["lines_of_agent_edits"] = value

        tabs_match = re.search(r"(\d+)\s*Tabs Accepted", text_content)
        if tabs_match:
            value = extract_numeric_value(tabs_match.group(1))
            if value is not None:
                metrics["tabs_accepted"] = value

        requests_match = re.search(
            r"(\d+)\s*Requests(?!\s*included)", text_content, re.IGNORECASE
        )
        if requests_match:
            value = extract_numeric_value(requests_match.group(1))
            if value is not None:
                metrics["total_requests"] = value

    except Exception as e:
        logger.error(f"Error extracting analytics metrics: {str(e)}")

    return metrics


def extract_user_info(soup: BeautifulSoup) -> Dict[str, Any]:
    """Extract user information from the dashboard"""
    user_info = {}

    try:
        text_content = soup.get_text()

        name_match = re.search(r"Piyush Gambhir", text_content)
        if name_match:
            user_info["name"] = "Piyush Gambhir"

        if "Pro" in text_content:
            user_info["plan"] = "Pro"

    except Exception as e:
        logger.error(f"Error extracting user info: {str(e)}")

    return user_info


def extract_chart_data(soup: BeautifulSoup) -> Dict[str, Any]:
    """Extract chart data and date range information"""
    chart_data = {}

    try:
        text_content = soup.get_text()

        date_match = re.search(r"(May \d{2} - Jun \d{2})", text_content)
        if date_match:
            chart_data["date_range"] = date_match.group(1)

        if "highcharts" in soup.get_text().lower() or soup.find("svg"):
            chart_data["chart_present"] = True

    except Exception as e:
        logger.error(f"Error extracting chart data: {str(e)}")

    return chart_data


async def scrape_cursor_metrics(
    url: str = "https://www.cursor.com/dashboard",
) -> Dict[str, Any]:
    """
    Scrape metrics from Cursor.com dashboard

    Args:
        url: Dashboard URL (default: https://www.cursor.com/dashboard)

    Returns:
        Dictionary containing extracted metrics
    """
    browser = None
    context = None
    page = None
    playwright = None

    try:
        logger.info(f"Starting Cursor metrics scrape for URL: {url}")

        browser, playwright, context, page = await launch_browser(create_context=True)

        await navigate_to_url(page=page, url=url, timeout=30000)

        await page.wait_for_load_state("networkidle")

        page_content = await get_html_content(page)
        if not page_content:
            raise Exception("Failed to retrieve page content")

        soup = BeautifulSoup(page_content, "html.parser")

        metrics = {
            "scraped_at": datetime.now().isoformat(),
            "url": url,
            "usage_metrics": extract_usage_metrics(soup),
            "analytics_metrics": extract_analytics_metrics(soup),
            "user_info": extract_user_info(soup),
            "chart_data": extract_chart_data(soup),
        }

        logger.info("Successfully extracted Cursor metrics")
        return {
            "success": True,
            "message": "Cursor metrics successfully scraped",
            "data": metrics,
        }

    except Exception as e:
        logger.error(f"Error scraping Cursor metrics: {str(e)}")
        return {"success": False, "error": str(e)}

    finally:
        try:
            if page:
                await page.close()
            if context:
                await context.close()
            if browser:
                await browser.close()
            if playwright:
                await playwright.stop()
        except Exception as cleanup_error:
            logger.error(f"Error during cleanup: {str(cleanup_error)}")


async def main():
    """Example usage"""
    print("🚀 Cursor.com Metrics Scraper")
    print("=" * 40)

    result = await scrape_cursor_metrics()

    if result["success"]:
        print("✅ Scraping successful!")
        data = result["data"]

        print(f"\n📊 Metrics (scraped at {data['scraped_at']}):")
        print("-" * 40)

        user_info = data.get("user_info", {})
        if user_info:
            print(
                f"👤 User: {user_info.get('name', 'Unknown')} ({user_info.get('plan', 'Unknown')})"
            )

        usage = data.get("usage_metrics", {})
        if "included_requests" in usage:
            req = usage["included_requests"]
            print(f"📈 Requests: {req['used']}/{req['total']} ({req['percentage']}%)")

        if "usage_based_spend" in usage:
            print(f"💰 Usage-Based Spend: {usage['usage_based_spend']}")

        analytics = data.get("analytics_metrics", {})
        if analytics:
            print("\n📊 Analytics:")
            if "lines_of_agent_edits" in analytics:
                print(f"   Lines of Agent Edits: {analytics['lines_of_agent_edits']:,}")
            if "tabs_accepted" in analytics:
                print(f"   Tabs Accepted: {analytics['tabs_accepted']:,}")
            if "total_requests" in analytics:
                print(f"   Total Requests: {analytics['total_requests']:,}")

        chart = data.get("chart_data", {})
        if chart:
            print(f"\n📅 Chart Data:")
            if "date_range" in chart:
                print(f"   Date Range: {chart['date_range']}")
            if "chart_present" in chart:
                print(f"   Chart Present: {chart['chart_present']}")

    else:
        print(f"❌ Scraping failed: {result['error']}")


if __name__ == "__main__":
    asyncio.run(main())

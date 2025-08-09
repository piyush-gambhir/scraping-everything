import re
from bs4 import BeautifulSoup
from utils.logger import setup_logger


logger = setup_logger(__name__)
WEBSITE_PROVIDER_LIST = [
    "dealerinspire.com",
    "dealereprocess.com",
    "sincrod.com",
    "dealeron.com",
    "dealer.com",
    "dealersync.com",
    "ansira.net",
    "dealercarsearch.com",
    "nativerank.com",
    "buildabrand.me",
    "dealerfire.com",
    "dealercenter.com",
    "sokall.com",
    "fusionzone.com",
    "dealereprocess.com",
    "overfuel.com",
    "ebizautos.com",
    "remorremorainc.com",
    "foxdealer.com",
    "complyauto.com",
    "jazelauto.com",
    "dealersync.com",
    "dealervenom.com",
    "carsforsale.com",
    "vehiclesnetwork.com",
    "dealerwebsite.com",
    "dealersocket.com",
    "webtechs.net",
    "velocity.com",
    "dealerspike.com",
    "v12software.com",
    "dealercue.com",
    "autocorner.com",
    "carprolive.com",
    "chromacars.com",
    "autoreno.com",
    "automanager.com",
    "allautonetwork.com",
    "homenetauto.com",
    "surgemetrix.com",
    "getmyauto.com",
    "searchoptics.com",
    "asnsoftware.com",
    "carbase.com",
    "pixelmotion.com",
    "promax.com",
    "sterlingemarketing.com",
    "321ignition.com",
    "dealerfront.com",
    "dealervision.com",
    "dealer.cloud",
    "liquidmotors.com",
    "speeddigital.com",
    "autofunds.com",
    "easycars.com",
    "bgdevelops.com",
    "motorlot.com",
    "motorcarmarketing.com",
    "prcopower.com",
    "dealeraccelerate.com",
    "autoclick.com",
    "styleshout.com",
    "web4cardealer.com",
    "fridaysystems.com",
    "carwizard.net",
    "autofusion.com",
]


def identify_website_provider(page_soup: BeautifulSoup) -> str | None:
    """
    Identifies the dealer provider based on the content of a BeautifulSoup object.

    Args:
        soup (BeautifulSoup): Parsed HTML content of the website.

    Returns:
        str: The identified dealer provider, or "Unknown" if not found.
    """

    try:
        if not page_soup:
            logger.warning("No soup provided to identify_dealer_provider.")
            return None

        provider_count = {}

        for provider in WEBSITE_PROVIDER_LIST:
            if provider.lower() == "dealer.com":
                pattern = re.compile(r"\bdealer\.com\b", re.IGNORECASE)
            else:
                pattern = re.compile(re.escape(provider), re.IGNORECASE)

            text_matches = page_soup.find_all(string=pattern)
            text_count = len(text_matches)

            def attr_match(tag, search_pattern=pattern):
                return any(
                    search_pattern.search(str(value)) for value in tag.attrs.values()
                )

            attr_matches = page_soup.find_all(attr_match)
            attr_count = len(attr_matches)

            total_count = text_count + attr_count
            provider_count[provider] = total_count

            logger.debug(f"Provider '{provider}' found {total_count} times.")

        max_provider = max(provider_count, key=provider_count.get)
        max_count = provider_count[max_provider]

        if max_count > 0:
            logger.info(f"Identified provider: {max_provider} with count: {max_count}")
            return max_provider

    except Exception as e:
        logger.error(f"Error identifying website provider: {e}")

    return None


# if __name__ == "__main__":
#     page_soup = asyncio.run(extract_raw_html_soup("https://craigsbestcars.com/"))
#     page_soup = page_soup.to_dict()
#     page_soup = page_soup.get("data").get("html_soup")
#     print(identify_website_provider(page_soup))

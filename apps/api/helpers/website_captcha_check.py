from bs4 import BeautifulSoup

from utils.logger import setup_logger

logger = setup_logger(__name__)


def website_captcha_check(page_soup: BeautifulSoup) -> bool:
    """
    Detects CAPTCHA or human verification elements on the page.
    Returns True if a CAPTCHA is detected, False otherwise.
    """
    captcha_detected = False

    captcha_selectors = [
        'iframe[src*="recaptcha"]',
        'div[class*="g-recaptcha"]',
        'div[id*="recaptcha"]',
        'iframe[src*="hcaptcha"]',
        'div[class*="h-captcha"]',
        'div[id*="hcaptcha"]',
        'div[id*="captcha"]',
        'input[name="captcha"]',
        'div[class*="human-verification"]',
        'div[id*="cf-wrapper"]',
        'div[id*="cf-challenge"]',
        'div[class*="cf-captcha"]',
        'iframe[src*="geo.captcha-delivery.com/captcha"]',
        'script[src*="ct.captcha-delivery.com"]',
        'div[class*="geetest"]',
        'div[id*="geetest"]',
        'script[src*="geetest"]',
        'iframe[src*="arkoselabs"]',
        'div[class*="arkose"]',
        'script[src*="arkoselabs"]',
        'img[src*="securimage"]',
        'input[name="captcha_code"]',
        'object[data*="securimage"]',
        'iframe[src*="solvemedia"]',
        'div[id*="adcopy"]',
        'script[src*="solvemedia"]',
        'div[id*="keycaptcha"]',
        'script[src*="keycaptcha"]',
        'input[name="capcode"]',
        'iframe[src*="funcaptcha"]',
        'div[class*="funcaptcha"]',
        'script[src*="funcaptcha"]',
        'img[src*="botdetect"]',
        'input[name="BDC_UserSpecifiedCaptcha"]',
        'object[data*="botdetect"]',
    ]

    html_length = len(str(page_soup))
    logger.debug(f"HTML length: {html_length}")
    if html_length < 250000:
        for selector in captcha_selectors:
            try:
                if page_soup.select(selector):
                    logger.warning(f"CAPTCHA detected: {selector}")
                    captcha_detected = True
                    break
            except Exception:
                pass

        if not captcha_detected:
            scripts = page_soup.find_all("script", attrs={"data-cfasync": "false"})
            for script in scripts:
                if script.get("src") and "captcha-delivery.com" in script.get("src"):
                    logger.warning("CAPTCHA detected: captcha-delivery.com script")
                    captcha_detected = True
                    break

        if captcha_detected:
            logger.warning(f"CAPTCHA detected in page with HTML length: {html_length}")
    else:
        logger.debug(
            f"Page HTML length ({html_length}) above threshold, skipping captcha check"
        )

    return captcha_detected

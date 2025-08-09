from bs4 import BeautifulSoup

from utils.logger import setup_logger

logger = setup_logger(__name__)


def website_captcha_check(page_soup: BeautifulSoup) -> bool:
    """
    Detects CAPTCHA or human verification elements on the page.
    Returns True if a CAPTCHA is detected, False otherwise.
    """
    captcha_detected = False

    # List of known CAPTCHA selectors
    captcha_selectors = [
        'iframe[src*="recaptcha"]',  # Google reCAPTCHA
        'div[class*="g-recaptcha"]',  # Google reCAPTCHA (v2)
        'div[id*="recaptcha"]',  # Google reCAPTCHA (v3)
        'iframe[src*="hcaptcha"]',  # hCaptcha
        'div[class*="h-captcha"]',  # hCaptcha element
        'div[id*="hcaptcha"]',  # hCaptcha block
        'div[id*="captcha"]',  # Generic CAPTCHA block
        'input[name="captcha"]',  # CAPTCHA input field
        'div[class*="human-verification"]',  # Generic human verification block
        'div[id*="cf-wrapper"]',  # Cloudflare CAPTCHA wrapper
        'div[id*="cf-challenge"]',  # Cloudflare challenge
        'div[class*="cf-captcha"]',  # Cloudflare CAPTCHA element
        'iframe[src*="geo.captcha-delivery.com/captcha"]',  # Geo Captcha
        'script[src*="ct.captcha-delivery.com"]',  # Captcha Delivery script
        'div[class*="geetest"]',  # Geetest CAPTCHA block
        'div[id*="geetest"]',  # Geetest CAPTCHA ID
        'script[src*="geetest"]',  # Geetest CAPTCHA script
        'iframe[src*="arkoselabs"]',  # Arkose Labs CAPTCHA (FunCaptcha)
        'div[class*="arkose"]',  # Arkose CAPTCHA block
        'script[src*="arkoselabs"]',  # Arkose Labs script
        'img[src*="securimage"]',  # Securimage CAPTCHA image
        'input[name="captcha_code"]',  # Securimage CAPTCHA input field
        'object[data*="securimage"]',  # Securimage CAPTCHA object
        'iframe[src*="solvemedia"]',  # Solve Media CAPTCHA
        'div[id*="adcopy"]',  # Solve Media ad copy
        'script[src*="solvemedia"]',  # Solve Media script
        'div[id*="keycaptcha"]',  # KeyCAPTCHA block
        'script[src*="keycaptcha"]',  # KeyCAPTCHA script
        'input[name="capcode"]',  # KeyCAPTCHA input field
        'iframe[src*="funcaptcha"]',  # FunCaptcha (Arkose Labs)
        'div[class*="funcaptcha"]',  # FunCaptcha element
        'script[src*="funcaptcha"]',  # FunCaptcha script
        'img[src*="botdetect"]',  # BotDetect CAPTCHA image
        'input[name="BDC_UserSpecifiedCaptcha"]',  # BotDetect CAPTCHA input
        'object[data*="botdetect"]',  # BotDetect CAPTCHA object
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

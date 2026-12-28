import re
from utils.logger import setup_logger

logger = setup_logger(__name__)


from . import is_vdp_url

MAKES = is_vdp_url.MAKES.copy()
MODELS = is_vdp_url.MODELS.copy()

NEGATIVE_KEYWORDS_PATTERN = re.compile(
    r"\b(?:logo|icon|banner|background|floor|widget|placeholder|google|yelp)\b",
    re.IGNORECASE,
)

VEHICLE_KEYWORDS_PATTERN = re.compile(
    r"\b(?:vehicle|car|inventory|used|new|certified|stock|vin|detail|specs|photos?|images|360|assets|inv|auto|sedan|suv|hybrid|electric|luxury|exterior|interior)\b",
    re.IGNORECASE,
)


STOCK_IMAGE_PATTERN = re.compile(
    r"(?:stock_images|inventory_images|vehicle_images|inventory|generic|oem)/.*?\.(?:jpg|jpeg|png|webp|gif)",
    re.IGNORECASE,
)
DEALER_DOMAIN_PATTERN = re.compile(r"pictures\.dealer\.com", re.IGNORECASE)

VEHICLE_IMAGE_PATTERN = re.compile(
    r"(?:/|^)(images|inventory|vehicles|cars|used|new|stock|vin|OEM|certified|photos?|gallery|exterior|interior|models?)/[^/?]*\.(?:jpg|jpeg|png|webp|tiff|gif)(?:\?.*)?$",
    re.IGNORECASE,
)

VIN_PATTERN = re.compile(r"/[A-HJ-NPR-Z0-9]{17}/", re.IGNORECASE)

WEIGHTS = {
    "vehicle_keywords": 1.0,
    "common_vehicle_image_patterns": 1.0,
    "id_pattern": 0.8,
    "negative_keywords": -2.0,
    "dealer_domain_bonus": 1.2,
    "inventory_or_vehicle_ids": 0.8,
    "stock_image_bonus": 1.0,
    "make_keywords": 0.6,
    "model_keywords": 0.6,
}


def matches_non_vehicle_context(url: str) -> bool:
    """
    Check if the URL is part of a non-vehicle context (like headers, banners, etc.)
    """
    return bool(re.search(r"/(header|footer|ads?|promotions?)/", url))


def matches_make_or_model_keywords(url: str) -> bool:
    """
    Check if the URL contains make or model keywords from the predefined lists.
    Ensures whole word matching and considers specific URL components.
    """
    url_lower = url.lower()
    path_components = re.split(r"[/?]", url_lower)
    for component in path_components:
        for make in MAKES:
            if make.lower() == component:
                return True
        for model in MODELS:
            if model.lower() == component:
                return True
    return False


def score_url(url: str) -> float:
    """
    Calculate a raw score indicating the likelihood that the URL is a vehicle image.
    """
    try:
        score = 0.0
        url_lower = url.lower()

        if DEALER_DOMAIN_PATTERN.search(url_lower):
            score += WEIGHTS["dealer_domain_bonus"]
            logger.debug("Dealer domain bonus applied.")

        if NEGATIVE_KEYWORDS_PATTERN.search(url_lower):
            score += WEIGHTS["negative_keywords"]
            logger.debug("Negative keywords penalty applied.")

        if VEHICLE_KEYWORDS_PATTERN.search(url_lower):
            score += WEIGHTS["vehicle_keywords"]
            logger.debug("Vehicle keywords bonus applied.")

        if matches_make_or_model_keywords(url):
            score += WEIGHTS["make_keywords"] + WEIGHTS["model_keywords"]
            logger.debug("Make/model keywords bonus applied.")

        if VEHICLE_IMAGE_PATTERN.search(url_lower):
            score += WEIGHTS["common_vehicle_image_patterns"]
            logger.debug("Vehicle image pattern bonus applied.")

        if STOCK_IMAGE_PATTERN.search(url_lower):
            score += WEIGHTS["stock_image_bonus"]
            logger.debug("Stock image pattern bonus applied.")

        if VIN_PATTERN.search(url):
            score += WEIGHTS["id_pattern"]
            logger.debug("VIN pattern bonus applied.")

        if matches_non_vehicle_context(url):
            score += -0.5
            logger.debug("Non-vehicle context penalty applied.")

        logger.debug(f"Final score for URL '{url}': {score}")
        return score

    except Exception as e:
        logger.error(f"Error scoring URL '{url}': {e}")
        return 0.0


def is_vehicle_image_url(url: str, threshold: float = 0.5) -> bool:
    """
    Determines whether the given URL is likely to be a vehicle image URL.
    """
    try:
        score = score_url(url)
        logger.debug(
            f"Vehicle image detection for URL '{url}': Raw Score={score}, Threshold={threshold}"
        )
        return score >= threshold

    except Exception as e:
        logger.error(f"Error checking if URL '{url}' is a vehicle image: {e}")
        return False

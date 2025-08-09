import re
from typing import List, Dict, Tuple

from utils.logger import setup_logger

logger = setup_logger(__name__)

VDP_PATTERNS = [
    r"/inventory/.*?\.htm",
    r"/inventory/.*?\.html",
    r"/vehicle/.*?",
    r"/cars/.*?/.*?",
    r"/auto/.*?/.*?",
    r"/used/.*?/.*?",
    r"/new/.*?/.*?",
    r"/certified/.*?/.*?",
    r"/detail/.*?",
    r"/vdp/.*?",
    r"/\d{4}-.*?",
    r"/vin/.*?",
    r"/stock/.*?",
    r"/certified/.*/.*?\.htm",
    r"/used/.*/.*?\.htm",
    r"/new/.*/.*?\.htm",
    r"/.*?/\d{4}-.*?-.*?\.htm",
    r"/.*?/used-.*?-.*?\.htm",
    r"/.*?/new-.*?-.*?\.htm",
    r"/inventory/.*?-.*?-.*?\.htm",
    r"/.*?/\d{4}-.*?-.*?-.*?\.htm",
]

VDP_CONFIG = {
    "weights": {
        "contains_year": 0.1,
        "contains_make": 0.1,
        "contains_model": 0.1,
        "contains_inventory": 0.15,
        "contains_used": 0.15,
        "contains_new": 0.15,
        "contains_certified": 0.15,
        "contains_vdp": 0.2,
        "has_significant_id": 0.5,
        "contains_negative_keywords": 1.0,
        "contains_for_sale": 0.3,
    },
    "negative_keywords": [
        "vehiclesearchresults",
        "blog",
        "search",
        "filter",
        "mobile-vin-scanner",
        "mobile-inventory-mgmt",
    ],
    "vdp_keywords": ["vin", "stock", "details", "vdp", "specs", "info"],
    "patterns": {
        "year": re.compile(r"\b(?:19[8-9]\d|20[0-2]\d|202[0-4])\b"),
        "used": re.compile(r"\bused\b", re.IGNORECASE),
        "new": re.compile(r"\bnew\b", re.IGNORECASE),
        "certified": re.compile(r"\bcertified\b", re.IGNORECASE),
        "negative_keywords": None,
        "vdp_keywords": None,
        "for_sale": re.compile(r"(for-sale|forsale)", re.IGNORECASE),
        "id": re.compile(
            r"[a-zA-Z0-9-]{17,40}|\b\d{7,}\b|\b[0-9a-f]{8}-[0-9a-f]{4}-"
            r"[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b",
            re.IGNORECASE,
        ),
    },
}

MAKES = [
    "Acura", "Alfa Romeo", "Aston Martin", "Audi", "Bentley", "BMW", "Buick",
    "Cadillac", "Chevrolet", "Chrysler", "Citroën", "Dacia", "Daewoo",
    "Daihatsu", "Dodge", "Ferrari", "Fiat", "Ford", "Genesis", "GMC",
    "Honda", "Hyundai", "Infiniti", "Isuzu", "Jaguar", "Jeep", "Kia",
    "Lamborghini", "Lancia", "Land Rover", "Lexus", "Lincoln", "Lotus",
    "Maserati", "Mazda", "McLaren", "Mercedes-Benz", "MINI", "Mitsubishi",
    "Nissan", "Pagani", "Peugeot", "Porsche", "Ram", "Renault",
    "Rolls-Royce", "Saab", "SEAT", "Skoda", "Smart", "SsangYong", "Subaru",
    "Suzuki", "Tesla", "Toyota", "Volkswagen", "Volvo", "Hummer", "Bugatti",
    "Koenigsegg", "Rivian", "Lucid", "Fisker", "Polestar", "Proton",
    "Perodua", "Mahindra", "Tata", "Maruti", "Geely", "BYD", "Changan",
    "Chery", "Great Wall", "Nio", "Wuling", "Baojun", "FAW", "Zotye",
    "Haval", "Datsun", "Holden", "Opel", "Vauxhall", "Scion", "Pontiac",
    "Oldsmobile", "Mercury", "Plymouth", "Saturn", "DeLorean", "Morgan",
    "TVR", "MG", "Rover", "Alpine", "Lada", "Moskvitch", "UAZ", "ZAZ",
    "GAZ", "Dongfeng", "JAC", "SAIC", "Zhongtong", "Tatra", "Spyker",
    "Vector", "Wiesmann", "Gumpert", "Sin Cars",
]

MODELS = [
    "Accord", "Alto", "Altima", "A4", "A6", "Avalon", "Beetle", "Blazer",
    "Bolt", "Bronco", "Camaro", "Camry", "Canyon", "Captiva", "Carnival",
    "Cayenne", "Civic", "Cherokee", "Charger", "Challenger", "Compass",
    "Corolla", "Cruze", "CX-5", "CX-9", "Defender", "Discovery", "Durango",
    "E-Class", "E-Pace", "Edge", "Elantra", "Enclave", "Encore", "Endeavor",
    "Escalade", "Escape", "Expedition", "Explorer", "F-150", "Fiesta",
    "Focus", "Forester", "Fusion", "Genesis G70", "Genesis G80", "Golf",
    "Grand Cherokee", "HR-V", "Highlander", "Hilux", "Impreza", "Insight",
    "Jetta", "Kicks", "Kona", "Land Cruiser", "Legacy", "Macan", "Malibu",
    "Mazda3", "Mazda6", "Model 3", "Model S", "Model X", "Model Y",
    "Mustang", "Navigator", "Odyssey", "Outback", "Outlander", "Palisade",
    "Passat", "Pathfinder", "Patrol", "Pilot", "Prius", "Q3", "Q5", "Q7",
    "Qashqai", "Range Rover", "Ranger", "RAV4", "Renegade", "Rogue",
    "Santa Fe", "Sentra", "Silverado", "Sonata", "Sorento", "Soul",
    "Sportage", "Supra", "Swift", "Tacoma", "Tahoe", "Taurus", "Taycan",
    "Telluride", "Terrain", "Tiguan", "Titan", "Touareg", "Trailblazer",
    "Traverse", "Tucson", "Tundra", "Velar", "Versa", "Veyron", "Vitara",
    "Voyager", "Wrangler", "XC40", "XC60", "XC90", "X5", "Yaris", "Z4",
    "Zafira", "Cybertruck", "Lucid Air", "Rivian R1T", "Rivian R1S",
    "Fisker Ocean", "Polestar 2", "Polestar 3", "Hummer EV",
    "Mustang Mach-E", "Chevy Bolt EUV", "Nissan Leaf", "Audi e-tron",
    "BMW i3", "Porsche Taycan", "Mazda MX-30", "Hyundai Ioniq 5",
    "Kia EV6", "Volkswagen ID.4", "Tesla Roadster", "Jaguar I-PACE",
    "Mercedes EQC", "Ford Maverick", "Ford Bronco Sport", "Ford Puma",
    "Renault Zoe", "Peugeot 208", "Skoda Octavia", "Fiat 500",
    "Alfa Romeo Giulia", "Ferrari Portofino", "Lamborghini Huracan",
    "McLaren 720S", "Pagani Huayra", "Rolls-Royce Phantom",
    "Bentley Bentayga", "Aston Martin DBX", "Genesis GV80",
]

def match_vdp_patterns(url: str) -> bool:
    """Check if a URL matches any of the VDP patterns."""
    for pattern in VDP_PATTERNS:
        if re.search(pattern, url, re.IGNORECASE):
            return True
    return False

def calculate_score_for_url(
    url: str,
    weights: Dict[str, float],
    makes: List[str],
    models: List[str],
    config: Dict,
) -> Tuple[str, float, Dict[str, float]]:
    """Calculates the score for a single URL."""
    try:
        score = 0.0
        individual_scores = {}

        vdp_pattern_match = match_vdp_patterns(url)
        individual_scores["vdp_pattern"] = (
            1.0 if vdp_pattern_match else 0.0
        ) * weights.get("contains_vdp", 0.2)

        make_matches = sum(1 for make in makes if make.lower() in url.lower())
        model_matches = sum(1 for model in models if model.lower() in url.lower())

        individual_scores["make"] = (
            1.0 if make_matches == 1 else (0.2 if make_matches > 1 else 0.0)
        ) * weights.get("contains_make", 0.1)

        individual_scores["model"] = (
            1.0 if model_matches == 1 else (0.2 if model_matches > 1 else 0.0)
        ) * weights.get("contains_model", 0.1)

        individual_scores["year"] = (
            1.0 if config["patterns"]["year"].search(url) else 0.0
        ) * weights.get("contains_year", 0.1)

        individual_scores["used"] = (
            1.0 if config["patterns"]["used"].search(url) else 0.0
        ) * weights.get("contains_used", 0.15)

        individual_scores["new"] = (
            1.0 if config["patterns"]["new"].search(url) else 0.0
        ) * weights.get("contains_new", 0.15)

        individual_scores["certified"] = (
            1.0 if config["patterns"]["certified"].search(url) else 0.0
        ) * weights.get("contains_certified", 0.15)

        individual_scores["negative"] = (
            -1.0 if config["patterns"]["negative_keywords"].search(url) else 0.0
        ) * weights.get("contains_negative_keywords", 1.0)

        vdp_matches = config["patterns"]["vdp_keywords"].findall(url)
        individual_scores["vdp_keywords"] = min(
            1.0, 0.25 * len(vdp_matches)
        ) * weights.get("contains_vdp", 0.2)

        individual_scores["significant_id"] = (
            1.0 if config["patterns"]["id"].search(url) else 0.0
        ) * weights.get("has_significant_id", 0.5)

        score = sum(individual_scores.values())
        logger.debug(f"URL score calculation completed for {url} with score {score}")
        return url, score, individual_scores
    except Exception as e:
        logger.error(f"Error calculating score for URL {url}: {e}")
        return url, 0.0, {}

def is_valid_vdp_url(url: str, score_threshold: float = 1.0) -> bool:
    """
    Determines whether the given URL is a valid VDP (Vehicle Detail Page) URL.

    Args:
        url (str): The URL to evaluate.
        score_threshold (float, optional): The minimum score required to consider the URL as a valid VDP.
                                           Defaults to 1.0.

    Returns:
        bool: True if the URL is a valid VDP URL, False otherwise.
    """
    try:
        negative_keywords_pattern = "|".join(
            re.escape(word) for word in VDP_CONFIG["negative_keywords"]
        )
        VDP_CONFIG["patterns"]["negative_keywords"] = re.compile(
            negative_keywords_pattern, re.IGNORECASE
        )

        vdp_keywords_pattern = "|".join(
            re.escape(word) for word in VDP_CONFIG["vdp_keywords"]
        )
        VDP_CONFIG["patterns"]["vdp_keywords"] = re.compile(
            vdp_keywords_pattern, re.IGNORECASE
        )

        _, score, _ = calculate_score_for_url(
            url=url,
            weights=VDP_CONFIG["weights"],
            makes=MAKES,
            models=MODELS,
            config=VDP_CONFIG,
        )

        is_valid = score >= score_threshold
        logger.info(f"VDP URL validation result for {url}: {is_valid} (score: {score})")
        return is_valid

    except Exception as e:
        logger.error(f"Error validating VDP URL '{url}': {e}")
        return False

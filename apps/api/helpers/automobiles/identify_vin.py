import re
from collections import Counter
from bs4 import BeautifulSoup
from typing import Optional


def identify_vin(soup: BeautifulSoup) -> Optional[str]:
    """
    Extract VIN numbers from BeautifulSoup object and return the most frequently occurring VIN.

    VIN pattern: 17 alphanumeric characters excluding I, O, Q for clarity.

    Args:
        soup (BeautifulSoup): BeautifulSoup object of the webpage

    Returns:
        Optional[str]: Most frequent VIN found, or None if no VINs found
    """
    # VIN pattern - 17 alphanumeric characters excluding I, O, Q
    vin_pattern = r"(?<![A-Z0-9])[A-HJ-NPR-Z0-9]{17}(?![A-Z0-9])"

    # Find all text in the soup
    text_content = soup.get_text(separator=" ", strip=True)

    # Find all VINs in text content using regex
    vins = re.findall(vin_pattern, text_content, re.IGNORECASE)

    # Also search in specific attributes that commonly contain VINs
    for element in soup.find_all(attrs={"class": True, "id": True, "data-vin": True}):
        # Check class names
        class_text = " ".join(element.get("class", []))
        vins.extend(re.findall(vin_pattern, class_text, re.IGNORECASE))

        # Check id attribute
        id_text = element.get("id", "")
        vins.extend(re.findall(vin_pattern, id_text, re.IGNORECASE))

        # Check data-vin attribute
        data_vin = element.get("data-vin", "")
        vins.extend(re.findall(vin_pattern, data_vin, re.IGNORECASE))

    # To filter out irrelevant VINs, count occurrences of each VIN
    if vins:
        # Count occurrences of each VIN found
        vin_counter = Counter(vins)

        # Sort by the most common VIN
        most_common_vin = vin_counter.most_common(1)

        if most_common_vin:
            return most_common_vin[0][0]

    # If no VIN found, return None
    return None

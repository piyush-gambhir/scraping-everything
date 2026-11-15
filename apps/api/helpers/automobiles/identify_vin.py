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
    vin_pattern = r"(?<![A-Z0-9])[A-HJ-NPR-Z0-9]{17}(?![A-Z0-9])"

    text_content = soup.get_text(separator=" ", strip=True)

    vins = re.findall(vin_pattern, text_content, re.IGNORECASE)

    for element in soup.find_all(attrs={"class": True, "id": True, "data-vin": True}):
        class_text = " ".join(element.get("class", []))
        vins.extend(re.findall(vin_pattern, class_text, re.IGNORECASE))

        id_text = element.get("id", "")
        vins.extend(re.findall(vin_pattern, id_text, re.IGNORECASE))

        data_vin = element.get("data-vin", "")
        vins.extend(re.findall(vin_pattern, data_vin, re.IGNORECASE))

    if vins:
        vin_counter = Counter(vins)

        most_common_vin = vin_counter.most_common(1)

        if most_common_vin:
            return most_common_vin[0][0]

    return None

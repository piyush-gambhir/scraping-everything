from urllib.parse import (
    urlparse,
    urlunparse,
    urlencode,
    parse_qs,
    urljoin,
    quote,
    unquote,
)

from utils.logger import setup_logger

logger = setup_logger(__name__)


def is_valid_url(url):
    """
    Checks if a URL is valid and properly formatted.

    Args:
        url (str): The URL to check.

    Returns:
        bool: True if the URL is valid, False otherwise.
    """
    parsed = urlparse(url)
    is_valid = bool(parsed.scheme and parsed.netloc)
    logger.debug(f"URL validation for '{url}': {is_valid}")
    return is_valid


def construct_url(scheme="https", netloc="", path="", query_params=None, fragment=""):
    """
    Constructs a URL from its components.

    Args:
    scheme (str): The URL scheme (e.g., 'http', 'https').
    netloc (str): The network location (domain name, e.g., 'example.com').
    path (str): The path of the resource (e.g., '/path/to/resource').
    query_params (dict): A dictionary of query parameters (e.g., {'key': 'value'}).
    fragment (str): The fragment (e.g., 'section1').

    Returns:
    str: The constructed URL.
    """
    if query_params:
        query_string = urlencode(query_params)
        logger.debug(f"Constructing URL with query params: {query_params}")
    else:
        query_string = ""
        logger.debug("Constructing URL without query params")

    url = urlunparse((scheme, netloc, path, "", query_string, fragment))
    logger.info(f"Constructed URL: {url}")
    return url


def parse_url(url):
    """
    Parses a URL and returns its components.

    Args:
    url (str): The URL to parse.

    Returns:
    dict: A dictionary with the URL's components.
    """
    parsed_url = urlparse(url)
    query_params = parse_qs(parsed_url.query)
    logger.debug(f"Parsed URL: {parsed_url}, Query Params: {query_params}")
    return {
        "scheme": parsed_url.scheme,
        "netloc": parsed_url.netloc,
        "path": parsed_url.path,
        "query_params": query_params,
        "fragment": parsed_url.fragment,
    }


def add_query_params(url, params):
    """
    Adds or updates query parameters in a URL.

    Args:
    url (str): The original URL.
    params (dict): A dictionary of query parameters to add or update.

    Returns:
    str: The updated URL with added query parameters.
    """
    parsed_url = urlparse(url)
    query_params = parse_qs(parsed_url.query)
    logger.debug(f"Adding/updating query params: {params} in URL: {url}")
    query_params.update(params)
    query_string = urlencode(query_params, doseq=True)

    updated_url = urlunparse(parsed_url._replace(query=query_string))
    logger.info(f"Updated URL with new query params: {updated_url}")
    return updated_url


def remove_query_params(url, params_to_remove):
    """
    Removes specific query parameters from a URL.

    Args:
    url (str): The original URL.
    params_to_remove (list): A list of query parameters to remove.

    Returns:
    str: The updated URL without the specified query parameters.
    """
    parsed_url = urlparse(url)
    query_params = parse_qs(parsed_url.query)

    logger.debug(f"Removing query params: {params_to_remove} from URL: {url}")
    for param in params_to_remove:
        query_params.pop(param, None)

    query_string = urlencode(query_params, doseq=True)
    updated_url = urlunparse(parsed_url._replace(query=query_string))
    logger.info(f"Updated URL after removing params: {updated_url}")
    return updated_url


def remove_all_query_params(url):
    """
    Removes all query parameters from a URL.
    """
    logger.debug(f"Removing all query parameters from URL: {url}")
    parsed_url = urlparse(url)
    updated_url = urlunparse(parsed_url._replace(query=""))
    logger.info(f"URL after removing all query params: {updated_url}")
    return updated_url


def join_url(base_url, relative_path):
    """
    Joins a base URL with a relative path to form a full URL.

    Args:
    base_url (str): The base URL.
    relative_path (str): The relative path to add to the base URL.

    Returns:
    str: The joined URL.
    """
    joined_url = urljoin(base_url, relative_path)
    logger.debug(
        f"Joined URL: {joined_url} from base: {base_url} and relative path: {relative_path}"
    )
    return joined_url


def encode_url_component(component):
    """
    Encodes a URL component (e.g., a query parameter or path segment).

    Args:
    component (str): The component to encode.

    Returns:
    str: The encoded component.
    """
    encoded_component = quote(component)
    logger.debug(
        f"Encoded URL component: {encoded_component} from original: {component}"
    )
    return encoded_component


def decode_url_component(component):
    """
    Decodes an encoded URL component.

    Args:
    component (str): The encoded component to decode.

    Returns:
    str: The decoded component.
    """
    decoded_component = unquote(component)
    logger.debug(
        f"Decoded URL component: {decoded_component} from encoded: {component}"
    )
    return decoded_component


def ensure_protocol(url):
    """
    Ensures that the URL has a protocol. Defaults to 'https://' if missing.
    """
    if not url.startswith(("http://", "https://")):
        logger.warning(f"Protocol missing in URL: {url}. Defaulting to 'https://'")
        return f"https://{url}"
    logger.debug(f"URL already has a protocol: {url}")
    return url

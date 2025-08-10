from datetime import datetime, date, timezone, timedelta

from utils.logger import setup_logger

logger = setup_logger(__name__)


def get_local_datetime() -> datetime:
    """Get the current local datetime."""
    return datetime.now()


def get_current_date() -> date:
    """Get the current date."""
    return date.today()


def get_utc_datetime() -> datetime:
    """Get the current UTC datetime."""
    return datetime.now(timezone.utc)


def get_timestamp_ms() -> int:
    """Get the current UTC timestamp in milliseconds."""
    return int(datetime.now(timezone.utc).timestamp() * 1000)


def get_current_timestamp():
    from datetime import datetime

    return datetime.now()


def format_datetime(dt: datetime, fmt: str = "%Y-%m-%d %H:%M:%S") -> str:
    """Format a datetime object to a string."""
    if not isinstance(dt, datetime):
        raise TypeError("Input must be a datetime object.")
    return dt.strftime(fmt)


def parse_datetime(dt_str: str, fmt: str = "%Y-%m-%d %H:%M:%S") -> datetime:
    """Parse a datetime string into a datetime object."""
    try:
        return datetime.strptime(dt_str, fmt)
    except ValueError as e:
        logger.error(f"Error parsing datetime string: {dt_str}. Exception: {e}")
        raise ValueError(f"Invalid datetime format: {e}") from e


def is_valid_datetime_format(dt_str: str, fmt: str = "%Y-%m-%d %H:%M:%S") -> bool:
    """Check if a string matches a given datetime format."""
    try:
        datetime.strptime(dt_str, fmt)
        return True
    except ValueError:
        return False


def time_difference_in_seconds(dt1: datetime, dt2: datetime) -> float:
    """Calculate the difference between two datetime objects in seconds."""
    if not isinstance(dt1, datetime) or not isinstance(dt2, datetime):
        raise TypeError("Both inputs must be datetime objects.")
    return abs((dt1 - dt2).total_seconds())


def add_days_to_date(base_date: date, days: int) -> date:
    """Add a specified number of days to a date."""
    if not isinstance(base_date, date):
        raise TypeError("Base date must be a date object.")
    return base_date + timedelta(days=days)


def now_isoformat() -> str:
    """Get the current UTC datetime in ISO 8601 format."""
    return datetime.now(timezone.utc).isoformat()


def timestamp_ms_str() -> str:
    """Get a compact timestamp string with millisecond precision (YYYYmmdd_HHMMSS_mmm)."""
    return datetime.now().strftime("%Y%m%d_%H%M%S_%f")[:-3]

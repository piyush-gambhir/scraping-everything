import logging
import sys
from typing import Dict, Any, Optional
import structlog
from structlog.types import EventDict, WrappedLogger
import json
from datetime import datetime

from app.config import settings


def add_timestamp(
    logger: WrappedLogger, method_name: str, event_dict: EventDict
) -> EventDict:
    """Add timestamp to log entries"""
    event_dict["timestamp"] = datetime.utcnow().isoformat() + "Z"
    return event_dict


def add_log_level(
    logger: WrappedLogger, method_name: str, event_dict: EventDict
) -> EventDict:
    """Add log level to event dict"""
    event_dict["level"] = method_name.upper()
    return event_dict


def add_service_info(
    logger: WrappedLogger, method_name: str, event_dict: EventDict
) -> EventDict:
    """Add service information to logs"""
    event_dict["service"] = "scraping-platform"
    event_dict["version"] = settings.app_version
    return event_dict


def filter_sensitive_data(
    logger: WrappedLogger, method_name: str, event_dict: EventDict
) -> EventDict:
    """Filter out sensitive information from logs"""

    sensitive_keys = {
        "password",
        "secret",
        "token",
        "key",
        "auth",
        "credential",
        "api_key",
        "openai_api_key",
        "anthropic_api_key",
        "google_api_key",
    }

    def _filter_dict(data: Dict[str, Any]) -> Dict[str, Any]:
        filtered = {}
        for key, value in data.items():
            if isinstance(key, str) and any(
                sensitive in key.lower() for sensitive in sensitive_keys
            ):
                if value:
                    # Show only first 4 and last 4 characters
                    filtered[key] = (
                        f"{str(value)[:4]}...{str(value)[-4:]}"
                        if len(str(value)) > 8
                        else "***"
                    )
                else:
                    filtered[key] = value
            elif isinstance(value, dict):
                filtered[key] = _filter_dict(value)
            elif isinstance(value, list):
                filtered[key] = [
                    _filter_dict(item) if isinstance(item, dict) else item
                    for item in value
                ]
            else:
                filtered[key] = value
        return filtered

    # Filter the event dict
    return _filter_dict(event_dict)


def format_exception(
    logger: WrappedLogger, method_name: str, event_dict: EventDict
) -> EventDict:
    """Format exception information"""

    exc_info = event_dict.pop("exc_info", None)
    if exc_info:
        import traceback

        event_dict["exception"] = {
            "type": exc_info[0].__name__ if exc_info[0] else None,
            "message": str(exc_info[1]) if exc_info[1] else None,
            "traceback": traceback.format_exception(*exc_info),
        }

    return event_dict


def setup_logging():
    """Configure structured logging for the application"""

    # Configure processors
    processors = [
        add_timestamp,
        add_log_level,
        add_service_info,
        filter_sensitive_data,
        format_exception,
        structlog.stdlib.filter_by_level,
        structlog.stdlib.add_logger_name,
        structlog.stdlib.PositionalArgumentsFormatter(),
        structlog.processors.StackInfoRenderer(),
        structlog.processors.format_exc_info,
        structlog.processors.UnicodeDecoder(),
    ]

    # Add JSON renderer for production, console for development
    if settings.debug:
        processors.append(structlog.dev.ConsoleRenderer())
    else:
        processors.append(structlog.processors.JSONRenderer())

    # Configure structlog
    structlog.configure(
        processors=processors,
        wrapper_class=structlog.stdlib.BoundLogger,
        logger_factory=structlog.stdlib.LoggerFactory(),
        cache_logger_on_first_use=True,
    )

    # Configure standard library logging
    log_level = getattr(logging, settings.log_level.upper(), logging.INFO)

    logging.basicConfig(
        format="%(message)s",
        stream=sys.stdout,
        level=log_level,
    )

    # Set levels for specific loggers
    logging.getLogger("uvicorn").setLevel(logging.INFO)
    logging.getLogger("fastapi").setLevel(logging.INFO)
    logging.getLogger("sqlalchemy.engine").setLevel(logging.WARNING)
    logging.getLogger("playwright").setLevel(logging.WARNING)

    # Set more verbose logging for our components in debug mode
    if settings.debug:
        logging.getLogger("scraping_platform").setLevel(logging.DEBUG)


class RequestLogger:
    """Logger for HTTP requests"""

    def __init__(self):
        self.logger = structlog.get_logger("request")

    async def log_request(
        self,
        method: str,
        url: str,
        status_code: int,
        duration: float,
        user_agent: Optional[str] = None,
        api_key_name: Optional[str] = None,
        error: Optional[str] = None,
    ):
        """Log HTTP request details"""

        log_data = {
            "method": method,
            "url": str(url),
            "status_code": status_code,
            "duration_ms": round(duration * 1000, 2),
            "user_agent": user_agent,
            "api_key_name": api_key_name,
        }

        if error:
            log_data["error"] = error
            self.logger.error("Request failed", **log_data)
        elif status_code >= 500:
            self.logger.error("Server error", **log_data)
        elif status_code >= 400:
            self.logger.warning("Client error", **log_data)
        else:
            self.logger.info("Request completed", **log_data)


class ExtractionLogger:
    """Logger for extraction operations"""

    def __init__(self):
        self.logger = structlog.get_logger("extraction")

    def log_extraction_start(
        self,
        job_id: str,
        urls_count: int,
        schema_name: str,
        provider: Optional[str] = None,
    ):
        """Log extraction job start"""
        self.logger.info(
            "Extraction job started",
            job_id=job_id,
            urls_count=urls_count,
            schema_name=schema_name,
            provider=provider,
        )

    def log_extraction_complete(
        self,
        job_id: str,
        duration: float,
        successful_count: int,
        failed_count: int,
        total_cost: float,
        total_tokens: int,
    ):
        """Log extraction job completion"""
        self.logger.info(
            "Extraction job completed",
            job_id=job_id,
            duration_seconds=round(duration, 2),
            successful_extractions=successful_count,
            failed_extractions=failed_count,
            total_cost=round(total_cost, 6),
            total_tokens=total_tokens,
            success_rate=round(
                successful_count / (successful_count + failed_count) * 100, 2
            )
            if (successful_count + failed_count) > 0
            else 0,
        )

    def log_provider_performance(
        self,
        provider: str,
        model: str,
        tokens_used: int,
        cost: float,
        duration: float,
        success: bool,
    ):
        """Log provider performance metrics"""
        self.logger.debug(
            "Provider performance",
            provider=provider,
            model=model,
            tokens_used=tokens_used,
            cost=round(cost, 6),
            duration_seconds=round(duration, 2),
            success=success,
        )


class PerformanceLogger:
    """Logger for performance metrics"""

    def __init__(self):
        self.logger = structlog.get_logger("performance")

    def log_cache_performance(
        self, operation: str, hit: bool, duration: float, key: Optional[str] = None
    ):
        """Log cache performance"""
        self.logger.debug(
            "Cache operation",
            operation=operation,
            cache_hit=hit,
            duration_ms=round(duration * 1000, 2),
            cache_key=key[:50] + "..." if key and len(key) > 50 else key,
        )

    def log_database_performance(
        self,
        operation: str,
        table: str,
        duration: float,
        rows_affected: Optional[int] = None,
    ):
        """Log database performance"""
        self.logger.debug(
            "Database operation",
            operation=operation,
            table=table,
            duration_ms=round(duration * 1000, 2),
            rows_affected=rows_affected,
        )

    def log_scraping_performance(
        self,
        url: str,
        mode: str,
        duration: float,
        content_length: int,
        success: bool,
        error: Optional[str] = None,
    ):
        """Log scraping performance"""
        log_data = {
            "url": url,
            "scraping_mode": mode,
            "duration_seconds": round(duration, 2),
            "content_length": content_length,
            "success": success,
        }

        if error:
            log_data["error"] = error
            self.logger.warning("Scraping failed", **log_data)
        else:
            self.logger.debug("Scraping completed", **log_data)


class SecurityLogger:
    """Logger for security events"""

    def __init__(self):
        self.logger = structlog.get_logger("security")

    def log_rate_limit_exceeded(
        self,
        client_id: str,
        endpoint: str,
        limit_type: str,
        current_usage: int,
        limit: int,
    ):
        """Log rate limit violations"""
        self.logger.warning(
            "Rate limit exceeded",
            client_id=client_id,
            endpoint=endpoint,
            limit_type=limit_type,
            current_usage=current_usage,
            limit=limit,
            usage_percentage=round(current_usage / limit * 100, 2) if limit > 0 else 0,
        )

    def log_authentication_failure(self, client_id: str, reason: str, endpoint: str):
        """Log authentication failures"""
        self.logger.warning(
            "Authentication failed",
            client_id=client_id,
            reason=reason,
            endpoint=endpoint,
        )

    def log_suspicious_activity(
        self, client_id: str, activity: str, details: Dict[str, Any]
    ):
        """Log suspicious activities"""
        self.logger.warning(
            "Suspicious activity detected",
            client_id=client_id,
            activity=activity,
            **details,
        )


# Global logger instances
request_logger = RequestLogger()
extraction_logger = ExtractionLogger()
performance_logger = PerformanceLogger()
security_logger = SecurityLogger()

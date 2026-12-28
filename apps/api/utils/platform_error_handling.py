from typing import Dict, Any, Optional, List
from fastapi import HTTPException, Request
from fastapi.responses import JSONResponse
import pydantic
import structlog
from enum import Enum
import traceback
import uuid
from datetime import datetime

from utils.models.extraction import ExtractionRequest
from utils.models.schema import ExtractionSchema

logger = structlog.get_logger()


class ErrorCode(Enum):
    INTERNAL_SERVER_ERROR = "INTERNAL_SERVER_ERROR"
    VALIDATION_ERROR = "VALIDATION_ERROR"
    NOT_FOUND = "NOT_FOUND"
    UNAUTHORIZED = "UNAUTHORIZED"
    RATE_LIMITED = "RATE_LIMITED"
    
    PROVIDER_UNAVAILABLE = "PROVIDER_UNAVAILABLE"
    PROVIDER_QUOTA_EXCEEDED = "PROVIDER_QUOTA_EXCEEDED"
    PROVIDER_AUTHENTICATION_ERROR = "PROVIDER_AUTHENTICATION_ERROR"
    PROVIDER_TIMEOUT = "PROVIDER_TIMEOUT"
    
    SCRAPING_FAILED = "SCRAPING_FAILED"
    INVALID_URL = "INVALID_URL"
    URL_UNREACHABLE = "URL_UNREACHABLE"
    CONTENT_BLOCKED = "CONTENT_BLOCKED"
    BROWSER_ERROR = "BROWSER_ERROR"
    
    INVALID_SCHEMA = "INVALID_SCHEMA"
    SCHEMA_VALIDATION_FAILED = "SCHEMA_VALIDATION_FAILED"
    
    JOB_NOT_FOUND = "JOB_NOT_FOUND"
    JOB_CANCELLED = "JOB_CANCELLED"
    JOB_TIMEOUT = "JOB_TIMEOUT"
    
    DATABASE_ERROR = "DATABASE_ERROR"
    CACHE_ERROR = "CACHE_ERROR"


class ScrapingPlatformError(Exception):
    """Base exception for scraping platform"""
    
    def __init__(
        self,
        message: str,
        error_code: ErrorCode,
        details: Optional[Dict[str, Any]] = None,
        status_code: int = 500
    ):
        self.message = message
        self.error_code = error_code
        self.details = details or {}
        self.status_code = status_code
        self.error_id = str(uuid.uuid4())
        self.timestamp = datetime.utcnow()
        super().__init__(message)


class ValidationError(ScrapingPlatformError):
    def __init__(self, message: str, details: Optional[Dict[str, Any]] = None):
        super().__init__(message, ErrorCode.VALIDATION_ERROR, details, 400)


class ProviderError(ScrapingPlatformError):
    def __init__(
        self, 
        message: str, 
        provider: str,
        error_code: ErrorCode = ErrorCode.PROVIDER_UNAVAILABLE,
        details: Optional[Dict[str, Any]] = None
    ):
        details = details or {}
        details["provider"] = provider
        super().__init__(message, error_code, details, 503)


class ScrapingError(ScrapingPlatformError):
    def __init__(
        self, 
        message: str, 
        url: str,
        error_code: ErrorCode = ErrorCode.SCRAPING_FAILED,
        details: Optional[Dict[str, Any]] = None
    ):
        details = details or {}
        details["url"] = url
        super().__init__(message, error_code, details, 500)


class SchemaError(ScrapingPlatformError):
    def __init__(self, message: str, details: Optional[Dict[str, Any]] = None):
        super().__init__(message, ErrorCode.INVALID_SCHEMA, details, 400)


class JobError(ScrapingPlatformError):
    def __init__(
        self, 
        message: str, 
        job_id: str,
        error_code: ErrorCode = ErrorCode.JOB_NOT_FOUND,
        details: Optional[Dict[str, Any]] = None
    ):
        details = details or {}
        details["job_id"] = job_id
        super().__init__(message, error_code, details, 404)


def create_error_response(
    error: ScrapingPlatformError,
    include_details: bool = True
) -> Dict[str, Any]:
    """Create standardized error response"""
    
    # Same envelope as the handlers in utils/error_handling/handlers.py
    response = {
        "success": False,
        "error": {
            "type": "platform_error",
            "code": error.error_code.value,
            "message": error.message,
            "error_id": error.error_id,
            "timestamp": error.timestamp.isoformat()
        }
    }
    
    if include_details and error.details:
        response["error"]["details"] = error.details
    
    return response


async def handle_scraping_platform_error(
    request: Request, 
    exc: ScrapingPlatformError
) -> JSONResponse:
    """Handle custom platform errors"""
    error_tracker.track_error(exc, {"path": request.url.path, "method": request.method})
    
    logger.error(
        "Platform error occurred",
        error_code=exc.error_code.value,
        error_id=exc.error_id,
        message=exc.message,
        details=exc.details,
        path=request.url.path,
        method=request.method
    )
    
    return JSONResponse(
        status_code=exc.status_code,
        content=create_error_response(exc)
    )


async def handle_http_exception(
    request: Request, 
    exc: HTTPException
) -> JSONResponse:
    """Handle FastAPI HTTP exceptions"""
    
    error_id = str(uuid.uuid4())
    
    logger.warning(
        "HTTP exception occurred",
        status_code=exc.status_code,
        detail=exc.detail,
        error_id=error_id,
        path=request.url.path,
        method=request.method
    )
    
    response = {
        "error": {
            "code": f"HTTP_{exc.status_code}",
            "message": exc.detail,
            "error_id": error_id,
            "timestamp": datetime.utcnow().isoformat()
        }
    }
    
    return JSONResponse(
        status_code=exc.status_code,
        content=response,
        headers=exc.headers
    )


async def handle_general_exception(
    request: Request, 
    exc: Exception
) -> JSONResponse:
    """Handle unexpected exceptions"""
    
    error_id = str(uuid.uuid4())
    
    logger.error(
        "Unexpected error occurred",
        error_type=type(exc).__name__,
        error_message=str(exc),
        error_id=error_id,
        path=request.url.path,
        method=request.method,
        traceback=traceback.format_exc()
    )
    
    response = {
        "error": {
            "code": ErrorCode.INTERNAL_SERVER_ERROR.value,
            "message": "An unexpected error occurred",
            "error_id": error_id,
            "timestamp": datetime.utcnow().isoformat()
        }
    }
    
    return JSONResponse(
        status_code=500,
        content=response
    )


def validate_url(url: str) -> str:
    """Validate and normalize URL"""
    import re
    
    if not url:
        raise ValidationError("URL is required")
    
    url_pattern = re.compile(
        r'^https?://'
        r'(?:(?:[A-Z0-9](?:[A-Z0-9-]{0,61}[A-Z0-9])?\.)+[A-Z][A-Z0-9-]{0,61}[A-Z0-9]\.?|'
        r'localhost|'
        r'\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3})'
        r'(?::\d+)?'
        r'(?:/?|[/?]\S+)$', re.IGNORECASE)
    
    if not url_pattern.match(url):
        raise ValidationError(f"Invalid URL format: {url}")
    
    if not url.lower().startswith(('http://', 'https://')):
        url = 'https://' + url
    
    return url


def _describe(error: pydantic.ValidationError) -> str:
    """The problems pydantic found, as "fields.0.type: Input should be ..."."""
    return "; ".join(
        f"{'.'.join(map(str, e['loc']))}: {e['msg']}" if e["loc"] else e["msg"]
        for e in error.errors()
    )


def validate_schema_data(schema_data: Any) -> Any:
    """Raise a SchemaError that says what is wrong, before any page is opened"""
    try:
        schema = ExtractionSchema.model_validate(schema_data)
    except pydantic.ValidationError as e:
        raise SchemaError(f"Invalid schema: {_describe(e)}") from e
    
    if not schema.fields:
        raise SchemaError("Invalid schema: it must have at least one field")
    
    return schema_data


def validate_extraction_request(request_data: Dict[str, Any]) -> Dict[str, Any]:
    """Validate extraction request data"""
    
    urls = request_data.get('urls')
    if not urls:
        raise ValidationError("At least one URL is required")
    if not isinstance(urls, list) or not all(isinstance(url, str) for url in urls):
        raise ValidationError("urls must be a list of strings")
    
    validated_urls = []
    for i, url in enumerate(request_data['urls']):
        try:
            validated_urls.append(validate_url(url))
        except ValidationError as e:
            raise ValidationError(f"Invalid URL at index {i}: {e.message}")
    
    request_data['urls'] = validated_urls
    
    if 'schema' not in request_data:
        raise ValidationError("Schema is required")
    
    validate_schema_data(request_data['schema'])
    
    try:
        ExtractionRequest.model_validate(request_data)
    except pydantic.ValidationError as e:
        raise ValidationError(f"Invalid request: {_describe(e)}") from e
    
    return request_data


class ErrorTracker:
    """Track and analyze errors for monitoring"""
    
    def __init__(self):
        self.error_counts: Dict[str, int] = {}
        self.error_history: List[Dict[str, Any]] = []
    
    def track_error(self, error: ScrapingPlatformError, context: Dict[str, Any] = None):
        """Track error occurrence"""
        
        self.error_counts[error.error_code.value] = self.error_counts.get(error.error_code.value, 0) + 1
        
        error_record = {
            'error_id': error.error_id,
            'error_code': error.error_code.value,
            'message': error.message,
            'timestamp': error.timestamp,
            'context': context or {}
        }
        
        self.error_history.append(error_record)
        
        if len(self.error_history) > 1000:
            self.error_history.pop(0)
    
    def get_error_stats(self) -> Dict[str, Any]:
        """Get error statistics"""
        
        return {
            'total_errors': len(self.error_history),
            'error_counts': self.error_counts.copy(),
            'recent_errors': self.error_history[-10:] if self.error_history else []
        }


error_tracker = ErrorTracker()
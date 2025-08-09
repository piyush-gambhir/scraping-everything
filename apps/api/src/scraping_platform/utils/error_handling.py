from typing import Dict, Any, Optional, List
from fastapi import HTTPException, Request
from fastapi.responses import JSONResponse
import structlog
from enum import Enum
import traceback
import uuid
from datetime import datetime

logger = structlog.get_logger()


class ErrorCode(Enum):
    # General errors
    INTERNAL_SERVER_ERROR = "INTERNAL_SERVER_ERROR"
    VALIDATION_ERROR = "VALIDATION_ERROR"
    NOT_FOUND = "NOT_FOUND"
    UNAUTHORIZED = "UNAUTHORIZED"
    RATE_LIMITED = "RATE_LIMITED"
    
    # LLM Provider errors
    PROVIDER_UNAVAILABLE = "PROVIDER_UNAVAILABLE"
    PROVIDER_QUOTA_EXCEEDED = "PROVIDER_QUOTA_EXCEEDED"
    PROVIDER_AUTHENTICATION_ERROR = "PROVIDER_AUTHENTICATION_ERROR"
    PROVIDER_TIMEOUT = "PROVIDER_TIMEOUT"
    
    # Scraping errors
    SCRAPING_FAILED = "SCRAPING_FAILED"
    INVALID_URL = "INVALID_URL"
    URL_UNREACHABLE = "URL_UNREACHABLE"
    CONTENT_BLOCKED = "CONTENT_BLOCKED"
    BROWSER_ERROR = "BROWSER_ERROR"
    
    # Schema errors
    INVALID_SCHEMA = "INVALID_SCHEMA"
    SCHEMA_VALIDATION_FAILED = "SCHEMA_VALIDATION_FAILED"
    
    # Job errors
    JOB_NOT_FOUND = "JOB_NOT_FOUND"
    JOB_CANCELLED = "JOB_CANCELLED"
    JOB_TIMEOUT = "JOB_TIMEOUT"
    
    # Database errors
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
    
    response = {
        "error": {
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
    
    # Basic URL format validation
    url_pattern = re.compile(
        r'^https?://'  # http:// or https://
        r'(?:(?:[A-Z0-9](?:[A-Z0-9-]{0,61}[A-Z0-9])?\.)+[A-Z]{2,6}\.?|'  # domain...
        r'localhost|'  # localhost...
        r'\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3})'  # ...or ip
        r'(?::\d+)?'  # optional port
        r'(?:/?|[/?]\S+)$', re.IGNORECASE)
    
    if not url_pattern.match(url):
        raise ValidationError(f"Invalid URL format: {url}")
    
    # Ensure URL has protocol
    if not url.startswith(('http://', 'https://')):
        url = 'https://' + url
    
    return url


def validate_schema_data(schema_data: Dict[str, Any]) -> Dict[str, Any]:
    """Validate schema data structure"""
    
    required_fields = ['name', 'description', 'fields']
    
    for field in required_fields:
        if field not in schema_data:
            raise SchemaError(f"Missing required field: {field}")
    
    if not isinstance(schema_data['fields'], list):
        raise SchemaError("Schema fields must be a list")
    
    if not schema_data['fields']:
        raise SchemaError("Schema must have at least one field")
    
    # Validate each field
    for i, field in enumerate(schema_data['fields']):
        validate_schema_field(field, f"fields[{i}]")
    
    return schema_data


def validate_schema_field(field: Dict[str, Any], path: str = "field") -> Dict[str, Any]:
    """Validate individual schema field"""
    
    required_field_attrs = ['name', 'type', 'description']
    
    for attr in required_field_attrs:
        if attr not in field:
            raise SchemaError(f"Missing required attribute '{attr}' in {path}")
    
    # Validate field type
    valid_types = ['string', 'integer', 'float', 'boolean', 'array', 'object', 'date', 'url', 'email']
    if field['type'] not in valid_types:
        raise SchemaError(f"Invalid field type '{field['type']}' in {path}. Valid types: {valid_types}")
    
    # Validate nested fields for object type
    if field['type'] == 'object' and 'nested_fields' in field:
        if not isinstance(field['nested_fields'], list):
            raise SchemaError(f"nested_fields must be a list in {path}")
        
        for i, nested_field in enumerate(field['nested_fields']):
            validate_schema_field(nested_field, f"{path}.nested_fields[{i}]")
    
    return field


def validate_extraction_request(request_data: Dict[str, Any]) -> Dict[str, Any]:
    """Validate extraction request data"""
    
    # Validate URLs
    if 'urls' not in request_data or not request_data['urls']:
        raise ValidationError("At least one URL is required")
    
    validated_urls = []
    for i, url in enumerate(request_data['urls']):
        try:
            validated_urls.append(validate_url(url))
        except ValidationError as e:
            raise ValidationError(f"Invalid URL at index {i}: {e.message}")
    
    request_data['urls'] = validated_urls
    
    # Validate schema
    if 'schema' not in request_data:
        raise ValidationError("Schema is required")
    
    validate_schema_data(request_data['schema'])
    
    # Validate optional parameters
    if 'timeout' in request_data:
        timeout = request_data['timeout']
        if not isinstance(timeout, int) or timeout < 5 or timeout > 300:
            raise ValidationError("Timeout must be between 5 and 300 seconds")
    
    if 'max_retries' in request_data:
        retries = request_data['max_retries']
        if not isinstance(retries, int) or retries < 0 or retries > 10:
            raise ValidationError("Max retries must be between 0 and 10")
    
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
        
        # Keep only last 1000 errors
        if len(self.error_history) > 1000:
            self.error_history.pop(0)
    
    def get_error_stats(self) -> Dict[str, Any]:
        """Get error statistics"""
        
        return {
            'total_errors': len(self.error_history),
            'error_counts': self.error_counts.copy(),
            'recent_errors': self.error_history[-10:] if self.error_history else []
        }


# Global error tracker
error_tracker = ErrorTracker()
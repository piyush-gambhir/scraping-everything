from typing import Any, Dict, Optional
from .error_codes import ErrorCode, ErrorType


class AppException(Exception):
    status_code: int = 500
    error_code: ErrorCode = ErrorCode.INTERNAL_SERVER_ERROR
    error_type: ErrorType = ErrorType.INTERNAL_SERVER_ERROR

    def __init__(
        self,
        message: str,
        code: Optional[ErrorCode] = None,
        type: Optional[ErrorType] = None,
        param: Optional[str] = None,
    ):
        self.message = message
        self.error_code = code or self.error_code
        self.error_type = type or self.error_type
        self.param = param
        super().__init__(message)

    def to_dict(self) -> Dict[str, Any]:
        error_response = {
            "message": self.message,
            "type": getattr(
                self.error_type, "value", str(self.error_type)
            ),  # Safe fallback
            "code": getattr(
                self.error_code, "value", str(self.error_code)
            ),  # Safe fallback
            "param": self.param,
        }

        return {"error": error_response}


class NotFoundError(AppException):
    status_code = 404
    error_code = ErrorCode.NOT_FOUND
    error_type = ErrorType.NOT_FOUND


class ValidationError(AppException):
    status_code = 400
    error_code = ErrorCode.VALIDATION_ERROR
    error_type = ErrorType.VALIDATION_ERROR

    def __init__(
        self,
        message: str,
        code: Optional[ErrorCode] = None,
        type: Optional[ErrorType] = None,
        param: Optional[str] = None,
    ):
        super().__init__(message, code, type, param)


class UnauthorizedError(AppException):
    status_code = 401
    error_code = ErrorCode.UNAUTHORIZED
    error_type = ErrorType.UNAUTHORIZED


class ForbiddenError(AppException):
    status_code = 403
    error_code = ErrorCode.FORBIDDEN
    error_type = ErrorType.FORBIDDEN


class InternalServerError(AppException):
    status_code = 500
    error_code = ErrorCode.INTERNAL_SERVER_ERROR
    error_type = ErrorType.INTERNAL_SERVER_ERROR

from typing import Union, Dict, Any

from app.models.response import APIResponseModel, ErrorResponse, ScriptResponseModel


def _normalize_error(error: Union[Dict[str, Any], ErrorResponse]) -> ErrorResponse:
    if isinstance(error, ErrorResponse):
        return error
    if not isinstance(error, dict):
        return ErrorResponse(message=str(error))
    return ErrorResponse(
        message=error.get("message"),
        type=error.get("type"),
        code=error.get("code"),
        param=error.get("param"),
    )


def convert_script_response_to_api(
    script_response: Union[ScriptResponseModel, Dict[str, Any]],
) -> APIResponseModel:
    """Convert a legacy ScriptResponse shape into the public API model."""
    if isinstance(script_response, ScriptResponseModel):
        error_field = script_response.error
        error_obj: ErrorResponse | None = None
        if isinstance(error_field, list) and error_field:
            error_obj = _normalize_error(error_field[0])
        elif isinstance(error_field, dict):
            error_obj = _normalize_error(error_field)  # type: ignore[arg-type]
        elif isinstance(error_field, ErrorResponse):
            error_obj = error_field

        return APIResponseModel(
            success=script_response.success,
            message=script_response.message,
            data=script_response.data,
            error=error_obj,
        )

    # Dict-like legacy response
    success = bool(script_response.get("success"))
    message = script_response.get("message")
    data = script_response.get("data")
    error_val = script_response.get("error")

    error_obj: ErrorResponse | None = None
    if isinstance(error_val, list) and error_val:
        error_obj = _normalize_error(error_val[0])
    elif isinstance(error_val, dict):
        error_obj = _normalize_error(error_val)
    elif error_val:
        error_obj = ErrorResponse(message=str(error_val))

    return APIResponseModel(
        success=success,
        message=message,
        data=data,
        error=error_obj,
    )

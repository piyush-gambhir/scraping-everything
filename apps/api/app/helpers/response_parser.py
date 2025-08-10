from app.models.response import APIResponseModel, ErrorResponse
from scraping_platform.models.response import ScriptResponseModel


def convert_script_response_to_api(
    script_response: ScriptResponseModel,
) -> APIResponseModel:
    """
    Convert a ScriptResponseModel instance into an APIResponseModel instance.
    """
    # Parse errors if they exist in the script response
    parsed_errors = [
        ErrorResponse(error_code=error.error_code, error_message=error.error_message)
        for error in script_response.errors or []
    ]

    # Determine the success status based on the script response status
    success = script_response.status == "success"

    return APIResponseModel(
        success=success,
        code=script_response.response_code or ("SUCCESS" if success else "ERROR"),
        app_code=script_response.response_code,
        message=script_response.message,
        data=script_response.data,
        error=parsed_errors,
    )

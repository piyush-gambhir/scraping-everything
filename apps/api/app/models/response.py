from pydantic import BaseModel, Field
from typing import Optional, Generic, TypeVar, List, Union

T = TypeVar("T")


class ErrorResponse(BaseModel):
    message: Optional[str] = Field(None, description="A human-readable error message.")
    type: Optional[str] = Field(
        None, description="A string indicating the type/category of the error."
    )
    param: Optional[Union[str, List[str]]] = Field(
        None, description="The parameter(s) associated with the error, if applicable."
    )
    code: Optional[str] = Field(None, description="A machine-readable error code.")


class APIResponseModel(BaseModel, Generic[T]):
    success: bool = Field(
        ..., description="Indicates whether the request was successful."
    )
    message: Optional[str] = Field(
        None, description="A brief message about the response."
    )
    data: Optional[T] = Field(None, description="The payload of the response.")
    error: Optional[ErrorResponse] = Field(
        None, description="Detailed error information, if applicable."
    )

    class Config:
        exclude_none = True

    def to_json(self) -> str:
        """Serialize the model to a JSON string."""
        return self.model_dump_json(exclude_none=True)

    def to_dict(self) -> dict:
        """Serialize the model to a dictionary."""
        return self.model_dump(exclude_none=True)


class ScriptResponseModel(BaseModel):
    """Lightweight response wrapper for internal helper/scraper utilities.

    This mirrors the shape expected by helper modules which sometimes return
    a single error or a list of errors.
    """

    success: bool = Field(..., description="Indicates success or failure")
    message: Optional[str] = Field(None, description="Optional message")
    data: Optional[dict] = Field(None, description="Optional payload")
    error: Optional[Union[ErrorResponse, List[ErrorResponse]]] = Field(
        None, description="Error information (single or multiple)"
    )

    class Config:
        exclude_none = True

    def to_json(self) -> str:
        return self.model_dump_json(exclude_none=True)

    def to_dict(self) -> dict:
        return self.model_dump(exclude_none=True)

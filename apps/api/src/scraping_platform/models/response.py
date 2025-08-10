from __future__ import annotations

from typing import Any, Generic, List, Optional, TypeVar, Union
from pydantic import BaseModel, Field


class ErrorResponse(BaseModel):
    message: Optional[str] = Field(None, description="A human-readable error message.")
    type: Optional[str] = Field(
        None, description="A string indicating the type/category of the error."
    )
    param: Optional[Union[str, List[str]]] = Field(
        None, description="The parameter(s) associated with the error, if applicable."
    )
    code: Optional[str] = Field(None, description="A machine-readable error code.")

    def to_json(self, exclude_none: bool = True) -> str:
        return self.model_dump_json(exclude_none=exclude_none)

    def to_dict(self, exclude_none: bool = True) -> dict:
        return self.model_dump(exclude_none=exclude_none)

    def __str__(self) -> str:
        return str(self.to_dict(exclude_none=True))


T = TypeVar("T")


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
        return self.model_dump_json(exclude_none=True)

    def to_dict(self) -> dict:
        return self.model_dump(exclude_none=True)


class ScriptResponseModel(BaseModel):
    success: bool
    message: Optional[str] = None
    data: Optional[Any] = None
    error: Optional[ErrorResponse] = None

    def to_json(self, exclude_none: bool = True) -> str:
        return self.model_dump_json(exclude_none=exclude_none)

    def to_dict(self, exclude_none: bool = True) -> dict:
        return self.model_dump(exclude_none=exclude_none)

    def __str__(self) -> str:
        return str(self.to_dict())

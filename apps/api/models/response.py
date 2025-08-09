from pydantic import BaseModel
from typing import Optional, Any


class ErrorResponse(BaseModel):
    message: Optional[str] = None
    type: Optional[str] = None
    param: Optional[str] = None
    code: Optional[str] = None

    def to_json(self, exclude_none: bool = True) -> str:
        return self.model_dump_json(exclude_none=exclude_none)

    def to_dict(self, exclude_none: bool = True) -> dict:
        return self.model_dump(exclude_none=exclude_none)

    def __str__(self):
        return self.to_dict(exclude_none=True)


class ScriptResponseModel(BaseModel):
    success: bool
    message: Optional[str] = None
    data: Optional[Any] = None
    error: Optional[ErrorResponse] = None

    def to_json(self, exclude_none: bool = True) -> str:
        """Serialize the model to a JSON string."""
        return self.model_dump_json(exclude_none=exclude_none)

    def to_dict(self, exclude_none: bool = True) -> dict:
        """Serialize the model to a dictionary."""
        return self.model_dump(exclude_none=exclude_none)

    def __str__(self):
        return self.to_dict()

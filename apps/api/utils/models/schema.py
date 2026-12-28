from typing import Dict, Any, List, Optional, Union, Type
from pydantic import BaseModel, Field, field_validator
from enum import Enum
import math
import re
from jsonschema import validate, ValidationError, FormatChecker


# str because ExtractionField holds the plain value ("string"), see use_enum_values.
class FieldType(str, Enum):
    STRING = "string"
    INTEGER = "integer"
    FLOAT = "float"
    BOOLEAN = "boolean"
    ARRAY = "array"
    OBJECT = "object"
    DATE = "date"
    URL = "url"
    EMAIL = "email"


class ExtractionField(BaseModel):
    name: str = Field(..., description="Field name")
    type: FieldType = Field(..., description="Data type")
    description: str = Field(..., description="Field description for LLM")
    required: bool = Field(default=True, description="Whether field is required")
    default: Optional[Any] = Field(default=None, description="Default value if not found")
    validation_regex: Optional[str] = Field(default=None, description="Regex for validation")
    min_length: Optional[int] = Field(default=None, description="Minimum string length")
    max_length: Optional[int] = Field(default=None, description="Maximum string length")
    min_value: Optional[Union[int, float]] = Field(default=None, description="Minimum numeric value")
    max_value: Optional[Union[int, float]] = Field(default=None, description="Maximum numeric value")
    allowed_values: Optional[List[Any]] = Field(default=None, description="List of allowed values")
    nested_fields: Optional[List['ExtractionField']] = Field(default=None, description="Nested fields of an object, or of the objects in an array")
    array_item_type: Optional[FieldType] = Field(default=None, description="Type of array items")
    
    class Config:
        use_enum_values = True

    @field_validator("validation_regex")
    @classmethod
    def _regex_compiles(cls, value: Optional[str]) -> Optional[str]:
        if value:
            try:
                re.compile(value)
            except re.error as e:
                raise ValueError(f"not a valid regular expression: {e}") from e
        return value


class ExtractionSchema(BaseModel):
    name: str = Field(..., description="Schema name")
    description: str = Field(..., description="Schema description")
    fields: List[ExtractionField] = Field(..., description="List of fields to extract")
    version: str = Field(default="1.0", description="Schema version")
    
    def to_json_schema(self) -> Dict[str, Any]:
        """Convert to JSON Schema format"""
        properties = {}
        required = []
        
        for field in self.fields:
            field_schema = self._field_to_json_schema(field)
            properties[field.name] = field_schema
            
            if field.required:
                required.append(field.name)
        
        return {
            "type": "object",
            "properties": properties,
            "required": required,
            "additionalProperties": False
        }
    
    def _field_to_json_schema(self, field: ExtractionField) -> Dict[str, Any]:
        """Convert single field to JSON Schema"""
        schema = {}
        
        type_mapping = {
            FieldType.STRING: "string",
            FieldType.INTEGER: "integer", 
            FieldType.FLOAT: "number",
            FieldType.BOOLEAN: "boolean",
            FieldType.ARRAY: "array",
            FieldType.OBJECT: "object",
            FieldType.DATE: "string",
            FieldType.URL: "string",
            FieldType.EMAIL: "string"
        }
        
        schema["type"] = type_mapping[field.type]
        schema["description"] = field.description
        
        formats = {FieldType.DATE: "date", FieldType.URL: "uri", FieldType.EMAIL: "email"}
        if field.type in formats:
            schema["format"] = formats[field.type]
        
        if field.min_length is not None:
            schema["minLength"] = field.min_length
        if field.max_length is not None:
            schema["maxLength"] = field.max_length
        
        if field.min_value is not None:
            schema["minimum"] = field.min_value
        if field.max_value is not None:
            schema["maximum"] = field.max_value
        
        if field.validation_regex:
            schema["pattern"] = field.validation_regex
        
        if field.allowed_values:
            schema["enum"] = field.allowed_values
        
        if field.type == FieldType.ARRAY and field.array_item_type:
            schema["items"] = {"type": type_mapping[field.array_item_type]}
            if field.array_item_type in formats:
                schema["items"]["format"] = formats[field.array_item_type]
        
        # Nested fields describe the object itself, or each object in an array.
        object_schema = self._object_schema(field, schema)
        if object_schema is not None:
            nested_properties = {}
            nested_required = []
            
            for nested_field in field.nested_fields:
                nested_properties[nested_field.name] = self._field_to_json_schema(nested_field)
                if nested_field.required:
                    nested_required.append(nested_field.name)
            
            object_schema["properties"] = nested_properties
            object_schema["required"] = nested_required
        
        if field.default is not None:
            schema["default"] = field.default
        
        return schema
    
    @staticmethod
    def _object_schema(
        field: ExtractionField, schema: Dict[str, Any]
    ) -> Optional[Dict[str, Any]]:
        """The part of a field's JSON Schema that its nested fields belong to"""
        if not field.nested_fields:
            return None
        if field.type == FieldType.OBJECT:
            return schema
        if field.type == FieldType.ARRAY and field.array_item_type == FieldType.OBJECT:
            return schema["items"]
        return None
    
    def to_llm_prompt(self) -> str:
        """Convert schema to LLM-friendly prompt format"""
        prompt = f"Extract the following data from the webpage content:\n\n"
        prompt += f"Schema: {self.name}\n"
        prompt += f"Description: {self.description}\n\n"
        prompt += "Fields to extract:\n"
        
        for field in self.fields:
            prompt += self._field_to_prompt(field, indent=0)
        
        prompt += "\nReturn the extracted data as valid JSON matching this exact structure. "
        prompt += "If a required field cannot be found, use null. "
        prompt += "If an optional field cannot be found, omit it from the response."
        
        return prompt
    
    def _field_to_prompt(self, field: ExtractionField, indent: int = 0) -> str:
        """Convert field to prompt description"""
        indent_str = "  " * indent
        field_type = field.type
        if field_type == FieldType.ARRAY and field.array_item_type:
            field_type = f"array of {field.array_item_type}"
        prompt = f"{indent_str}- {field.name} ({field_type})"
        
        if field.required:
            prompt += " [REQUIRED]"
        else:
            prompt += " [OPTIONAL]"
        
        prompt += f": {field.description}"
        
        if field.allowed_values:
            prompt += f" (allowed values: {', '.join(map(str, field.allowed_values))})"
        
        if field.validation_regex:
            prompt += f" (pattern: {field.validation_regex})"
        
        if field.min_length or field.max_length:
            constraints = []
            if field.min_length:
                constraints.append(f"min length: {field.min_length}")
            if field.max_length:
                constraints.append(f"max length: {field.max_length}")
            prompt += f" ({', '.join(constraints)})"
        
        if field.min_value is not None or field.max_value is not None:
            constraints = []
            if field.min_value is not None:
                constraints.append(f"min: {field.min_value}")
            if field.max_value is not None:
                constraints.append(f"max: {field.max_value}")
            prompt += f" ({', '.join(constraints)})"
        
        prompt += "\n"
        
        if field.nested_fields:
            for nested_field in field.nested_fields:
                prompt += self._field_to_prompt(nested_field, indent + 1)
        
        return prompt


class SchemaValidator:
    def __init__(self, schema: ExtractionSchema):
        self.schema = schema
        self.json_schema = schema.to_json_schema()
    
    def validate(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """Clean extracted data, then check it against the schema"""
        try:
            data = self._clean_object(data, self.schema.fields)
            validate(instance=data, schema=self.json_schema, format_checker=FormatChecker())
            return {"valid": True, "data": data, "errors": []}
        except ValidationError as e:
            return {"valid": False, "data": data, "errors": [str(e)]}
        except Exception as e:
            return {
                "valid": False,
                "data": data,
                "errors": [f"Validation error: {str(e)}"],
            }
    
    def _clean_object(self, data: Any, fields: List[ExtractionField]) -> Any:
        """Fill in defaults, leave out optional fields without a value, clean the rest.

        A required field without a value stays null or missing, so validation reports it.
        """
        if not isinstance(data, dict):
            return data
        
        cleaned = dict(data)
        for field in fields:
            if cleaned.get(field.name) is not None:
                cleaned[field.name] = self._clean_field_value(cleaned[field.name], field)
            elif field.default is not None:
                cleaned[field.name] = field.default
            elif not field.required:
                cleaned.pop(field.name, None)
        return cleaned
    
    def _clean_field_value(self, value: Any, field: ExtractionField) -> Any:
        """Convert a value to the type of its field.

        A value that does not convert stays as it is, so validation reports it.
        """
        if field.type == FieldType.ARRAY and isinstance(value, list):
            return [self._clean_item(item, field) for item in value]
        if field.type == FieldType.OBJECT and field.nested_fields:
            return self._clean_object(value, field.nested_fields)
        return self._clean_scalar(value, field.type)
    
    def _clean_item(self, item: Any, field: ExtractionField) -> Any:
        if field.array_item_type == FieldType.OBJECT and field.nested_fields:
            return self._clean_object(item, field.nested_fields)
        return self._clean_scalar(item, field.array_item_type)
    
    @staticmethod
    def _clean_scalar(value: Any, field_type: Optional[str]) -> Any:
        is_number = isinstance(value, (int, float)) and not isinstance(value, bool)
        text = value.strip() if isinstance(value, str) else None
        
        if field_type in (
            FieldType.STRING,
            FieldType.DATE,
            FieldType.URL,
            FieldType.EMAIL,
        ):
            if text is not None:
                return text
            if is_number and field_type == FieldType.STRING:
                return str(value)
        elif field_type in (FieldType.INTEGER, FieldType.FLOAT):
            if text is not None:
                try:
                    if field_type == FieldType.INTEGER:
                        return int(text)
                    number = float(text)
                    # JSON has no NaN or infinity
                    return number if math.isfinite(number) else value
                except ValueError:
                    return value
        elif field_type == FieldType.BOOLEAN:
            if text is not None:
                if text.lower() in ("true", "1", "yes", "on"):
                    return True
                if text.lower() in ("false", "0", "no", "off"):
                    return False
            elif is_number and value in (0, 1):
                return bool(value)
        
        return value


class CommonSchemas:
    
    @staticmethod
    def ecommerce_product() -> ExtractionSchema:
        return ExtractionSchema(
            name="ecommerce_product",
            description="Extract product information from e-commerce pages",
            fields=[
                ExtractionField(
                    name="title",
                    type=FieldType.STRING,
                    description="Product title or name",
                    required=True
                ),
                ExtractionField(
                    name="price",
                    type=FieldType.FLOAT,
                    description="Current product price",
                    required=True,
                    min_value=0
                ),
                ExtractionField(
                    name="original_price",
                    type=FieldType.FLOAT,
                    description="Original price before discount",
                    required=False,
                    min_value=0
                ),
                ExtractionField(
                    name="description",
                    type=FieldType.STRING,
                    description="Product description",
                    required=False
                ),
                ExtractionField(
                    name="brand",
                    type=FieldType.STRING,
                    description="Brand name",
                    required=False
                ),
                ExtractionField(
                    name="availability",
                    type=FieldType.STRING,
                    description="Stock availability status",
                    required=False,
                    allowed_values=["in_stock", "out_of_stock", "limited", "pre_order"]
                ),
                ExtractionField(
                    name="rating",
                    type=FieldType.FLOAT,
                    description="Average customer rating",
                    required=False,
                    min_value=0,
                    max_value=5
                ),
                ExtractionField(
                    name="review_count",
                    type=FieldType.INTEGER,
                    description="Number of customer reviews",
                    required=False,
                    min_value=0
                ),
                ExtractionField(
                    name="images",
                    type=FieldType.ARRAY,
                    description="Product image URLs",
                    required=False,
                    array_item_type=FieldType.URL
                )
            ]
        )
    
    @staticmethod
    def news_article() -> ExtractionSchema:
        return ExtractionSchema(
            name="news_article",
            description="Extract article information from news websites",
            fields=[
                ExtractionField(
                    name="headline",
                    type=FieldType.STRING,
                    description="Article headline or title",
                    required=True
                ),
                ExtractionField(
                    name="author",
                    type=FieldType.STRING,
                    description="Article author name",
                    required=False
                ),
                ExtractionField(
                    name="publish_date",
                    type=FieldType.DATE,
                    description="Article publication date",
                    required=False
                ),
                ExtractionField(
                    name="content",
                    type=FieldType.STRING,
                    description="Full article content/body",
                    required=True
                ),
                ExtractionField(
                    name="summary",
                    type=FieldType.STRING,
                    description="Article summary or excerpt",
                    required=False,
                    max_length=500
                ),
                ExtractionField(
                    name="category",
                    type=FieldType.STRING,
                    description="Article category or section",
                    required=False
                ),
                ExtractionField(
                    name="tags",
                    type=FieldType.ARRAY,
                    description="Article tags or keywords",
                    required=False,
                    array_item_type=FieldType.STRING
                )
            ]
        )
    
    @staticmethod
    def job_listing() -> ExtractionSchema:
        return ExtractionSchema(
            name="job_listing",
            description="Extract job posting information",
            fields=[
                ExtractionField(
                    name="title",
                    type=FieldType.STRING,
                    description="Job title",
                    required=True
                ),
                ExtractionField(
                    name="company",
                    type=FieldType.STRING,
                    description="Company name",
                    required=True
                ),
                ExtractionField(
                    name="location",
                    type=FieldType.STRING,
                    description="Job location",
                    required=False
                ),
                ExtractionField(
                    name="salary_min",
                    type=FieldType.INTEGER,
                    description="Minimum salary",
                    required=False,
                    min_value=0
                ),
                ExtractionField(
                    name="salary_max",
                    type=FieldType.INTEGER,
                    description="Maximum salary", 
                    required=False,
                    min_value=0
                ),
                ExtractionField(
                    name="job_type",
                    type=FieldType.STRING,
                    description="Employment type",
                    required=False,
                    allowed_values=["full_time", "part_time", "contract", "internship", "remote"]
                ),
                ExtractionField(
                    name="description",
                    type=FieldType.STRING,
                    description="Job description",
                    required=False
                ),
                ExtractionField(
                    name="requirements",
                    type=FieldType.ARRAY,
                    description="Job requirements",
                    required=False,
                    array_item_type=FieldType.STRING
                )
            ]
        )

import PyPDF2
from fastapi import Request, APIRouter
import requests
from io import BytesIO

from scraping_platform.models.response import APIResponseModel
from app.utils.error_handling.exceptions import ValidationError, InternalServerError
from utils.logger import setup_logger

logger = setup_logger(__name__)

router = APIRouter()


@router.post("/pdf/to_text")
async def pdf_to_text(request: Request):
    request_data = await request.json()
    pdf_url = request_data.get("pdf_url")

    # Validate URL
    if not pdf_url:
        raise ValidationError(
            message="PDF URL is required",
            code="VALIDATION_ERROR",
            type="VALIDATION_ERROR",
        )

    try:
        # Download PDF
        response = requests.get(pdf_url)

        # Check if the response is successful
        if response.status_code != 200:
            raise ValidationError(
                message="Failed to fetch the PDF file",
                code="VALIDATION_ERROR",
                type="VALIDATION_ERROR",
            )

        # Use BytesIO to read the content in memory
        pdf_file = BytesIO(response.content)
        pdf_reader = PyPDF2.PdfReader(pdf_file)

        text = ""
        # Extract text from each page
        for page_num in range(len(pdf_reader.pages)):
            page = pdf_reader.pages[page_num]
            text += page.extract_text()

        # Return the extracted text in the response
        return APIResponseModel(
            success=True,
            data={"text": text},
        )

    except Exception as e:
        logger.error(f"Error processing PDF: {str(e)}")
        raise InternalServerError(
            message="Internal server error",
            code="UNHANDLED_ERROR",
            type="INTERNAL_SERVER_ERROR",
        )

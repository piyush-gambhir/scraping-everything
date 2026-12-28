def convert_word_to_pdf_docx2pdf(input_file, output_file):
    from docx2pdf import convert

    convert(input_file, output_file)


def convert_pdf_to_word_pdf2docx(input_file, output_file):
    from pdf2docx import Converter

    cv = Converter(input_file)
    try:
        cv.convert(output_file, start=0, end=None)
    finally:
        cv.close()


# Retain the old import for callers using the PDF-to-Word implementation.
convert_word_to_pdf_pdf2docx = convert_pdf_to_word_pdf2docx

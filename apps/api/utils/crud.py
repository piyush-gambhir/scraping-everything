import gspread
from google.oauth2.service_account import Credentials


def authenticate_google_sheets(credentials_file: str):
    # Authenticate using a service account JSON file
    scopes = [
        "https://www.googleapis.com/auth/spreadsheets",
        "https://www.googleapis.com/auth/drive",
    ]
    credentials = Credentials.from_service_account_file(credentials_file, scopes=scopes)
    client = gspread.authorize(credentials)
    return client


def open_google_sheet(client, sheet_name_or_url: str):
    try:
        if sheet_name_or_url.startswith("http"):
            sheet = client.open_by_url(sheet_name_or_url)
        else:
            sheet = client.open(sheet_name_or_url)
        return sheet
    except Exception as e:
        print(f"Error opening sheet: {e}")
        return None


def read_sheet_data(sheet, worksheet_name: str):
    try:
        worksheet = sheet.worksheet(worksheet_name)
        data = worksheet.get_all_records()  # Returns data as a list of dictionaries
        return data
    except Exception as e:
        print(f"Error reading data: {e}")
        return None


def write_sheet_data(sheet, worksheet_name: str, data: list, append: bool = True):
    try:
        worksheet = sheet.worksheet(worksheet_name)
        if append:
            worksheet.append_rows(data)
        else:
            worksheet.clear()  # Clears all existing data
            worksheet.update("A1", data)  # Overwrites data starting from cell A1
    except Exception as e:
        print(f"Error writing data: {e}")


def find_and_update_cell(
    sheet, worksheet_name: str, search_value: str, update_value: str
):
    try:
        worksheet = sheet.worksheet(worksheet_name)
        cell = worksheet.find(search_value)
        if cell:
            worksheet.update_cell(cell.row, cell.col, update_value)
            print(
                f"Updated cell at row {cell.row}, col {cell.col} with value '{update_value}'"
            )
        else:
            print(f"Value '{search_value}' not found.")
    except Exception as e:
        print(f"Error finding and updating cell: {e}")


def delete_row_by_value(sheet, worksheet_name: str, value: str):
    try:
        worksheet = sheet.worksheet(worksheet_name)
        cell = worksheet.find(value)
        if cell:
            worksheet.delete_rows(cell.row)
            print(f"Deleted row {cell.row} containing value '{value}'")
        else:
            print(f"Value '{value}' not found in any row.")
    except Exception as e:
        print(f"Error deleting row: {e}")

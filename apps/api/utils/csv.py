import csv
import os
from typing import List, Dict, Any

from utils.logger import setup_logger

logger = setup_logger(__name__)


def read_csv(file_path) -> List[Dict[str, Any]]:
    """
    Reads a CSV file and returns a list of dictionaries, where each dictionary represents a row.

    Args:
    file_path (str): The path to the CSV file.

    Returns:
    list: A list of dictionaries with the CSV data.
    """

    data = []
    try:
        with open(file_path, mode="r", newline="", encoding="utf-8") as csvfile:
            reader = csv.DictReader(csvfile)
            for row in reader:
                data.append(row)
        return data
    except Exception as e:
        logger.error(f"Error reading CSV file {file_path}: {e}")
        raise


def write_csv(
    output_file_path: str, rows: List[Dict[str, Any]], field_names: List[str]
):
    """
    Writes a list of dictionaries to a CSV file.

    Args:
    output_file_path (str): The path to the CSV file.
    rows (list): A list of dictionaries with the data to write.
    field_names (list): The column names for the CSV.

    Returns:
    None
    """
    try:
        logger.info(f"Writing CSV file to {output_file_path}")

        if not rows:
            logger.warning("Data is empty. CSV file will be created with only headers.")
            with open(
                output_file_path, mode="w", newline="", encoding="utf-8"
            ) as csvfile:
                writer = csv.DictWriter(csvfile, fieldnames=field_names)
                writer.writeheader()
            return

        with open(output_file_path, mode="w", newline="", encoding="utf-8") as csvfile:
            writer = csv.DictWriter(csvfile, fieldnames=field_names)
            writer.writeheader()
            for row in rows:
                filtered_row = {k: v for k, v in row.items() if k in field_names}
                writer.writerow(filtered_row)

        logger.info(f"CSV file written to {output_file_path}")
        logger.debug(f"Number of rows written: {len(rows)}")

    except Exception as e:
        logger.error(f"Error writing CSV file {output_file_path}: {e}")
        raise


def append_csv(file_path, data, fieldnames):
    """
    Appends a list of dictionaries to an existing CSV file.

    Args:
    file_path (str): The path to the CSV file.
    data (list): A list of dictionaries with the data to append.
    fieldnames (list): The column names for the CSV.

    Returns:
    None
    """
    try:
        with open(file_path, mode="a", newline="", encoding="utf-8") as csvfile:
            writer = csv.DictWriter(csvfile, fieldnames=fieldnames)
            writer.writerows(data)
        logger.info(f"Successfully appended data to CSV file: {file_path}")
    except Exception as e:
        logger.error(f"Error appending to CSV file {file_path}: {e}")
        raise


def append_or_create_csv(file_path, data, fieldnames):
    """
    Appends to an existing CSV file or creates a new one if it does not exist.

    Args:
    file_path (str): The path to the CSV file.
    data (list): A list of dictionaries with the data to write.
    fieldnames (list): The column names for the CSV.

    Returns:
    None
    """
    try:
        # Check if file exists, if not, create it and write the header
        file_exists = os.path.exists(file_path)

        with open(
            file_path, mode="a" if file_exists else "w", newline="", encoding="utf-8"
        ) as csvfile:
            writer = csv.DictWriter(csvfile, fieldnames=fieldnames)

            if not file_exists:
                writer.writeheader()  # Write header if it's a new file
                logger.info(f"Created new CSV file: {file_path}")
            else:
                logger.info(f"Appending to existing CSV file: {file_path}")

            writer.writerows(data)
        logger.info(f"Successfully wrote data to CSV file: {file_path}")
    except Exception as e:
        logger.error(f"Error writing to CSV file {file_path}: {e}")
        raise

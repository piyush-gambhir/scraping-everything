import json
import os
import pandas as pd

from utils.logger import setup_logger

logger = setup_logger(__name__)


def read_json(file_path):
    """
    Reads a JSON file and returns its content.

    Args:
    file_path (str): The path to the JSON file.

    Returns:
    dict or list: The content of the JSON file as a dictionary or list.
    """
    try:
        with open(file_path, "r", encoding="utf-8") as json_file:
            data = json.load(json_file)
        return data
    except Exception as e:
        print(f"Error reading JSON file {file_path}: {e}")
        return None


def write_json(file_path, data):
    """
    Writes a Python dictionary or list to a JSON file.

    Args:
    file_path (str): The path to the JSON file.
    data (dict or list): The data to write to the JSON file.

    Returns:
    None
    """
    try:
        if not data:
            logger.error("Data is empty. Cannot write to file.")
            return

        directory = os.path.dirname(file_path)
        os.makedirs(directory, exist_ok=True)
        logger.info(f"Ensured directory exists: {directory}")

        logger.info(f"Writing JSON data to {file_path}")
        with open(file_path, "w", encoding="utf-8") as json_file:
            json.dump(data, json_file, ensure_ascii=False, indent=4)
    except OSError as os_error:
        logger.error(f"OS error while writing JSON file {file_path}: {str(os_error)}")
        raise
    except Exception as e:
        logger.error(f"Error writing JSON file {file_path}: {e}")
        raise RuntimeError(f"Failed to write JSON to {file_path}") from e


def append_or_create_json(file_path, new_data):
    """
    Appends new data to an existing JSON file.
    """
    try:
        if os.path.exists(file_path):
            with open(file_path, "a", encoding="utf-8") as json_file:
                json.dump(new_data, json_file)
                json_file.write("\n")
        else:
            write_json(file_path, new_data)
    except Exception as e:
        logger.error(f"Error appending JSON file {file_path}: {e}")
        raise


def csv_to_json(file_path, json_path):
    """
    Converts a CSV file to a JSON file.

    Args:
    file_path (str): The path to the CSV file.
    json_path (str): The path where the JSON file ̰ will be saved.

    Returns:
    None
    """
    try:
        df = pd.read_csv(file_path)
        df.to_json(json_path, orient="records", indent=4)
    except Exception as e:
        print(f"Error converting CSV to JSON: {e}")


def json_to_csv(file_path, csv_path):
    """
    Converts a JSON file to a CSV file.

    Args:
    file_path (str): The path to the JSON file.
    csv_path (str): The path where the CSV file will be saved.

    Returns:
    None
    """
    try:
        df = pd.read_json(file_path)
        df.to_csv(csv_path, index=False)
    except Exception as e:
        print(f"Error converting JSON to CSV: {e}")


def json_to_dataframe(file_path):
    """
    Converts a JSON file to a Pandas DataFrame.

    Args:
    file_path (str): The path to the JSON file.

    Returns:
    DataFrame: A Pandas DataFrame containing the JSON data.
    """
    try:
        data = read_json(file_path)
        df = pd.DataFrame(data)
        return df
    except Exception as e:
        print(f"Error converting JSON to DataFrame: {e}")
        return None


def dataframe_to_json(df, file_path, orient="records"):
    """
    Converts a Pandas DataFrame to a JSON file.

    Args:
    df (DataFrame): The Pandas DataFrame to convert.
    file_path (str): The path where the JSON file will be saved.
    orient (str): The format of the JSON. Default is 'records'.

    Returns:
    None
    """
    try:
        df.to_json(file_path, orient=orient, indent=4)
    except Exception as e:
        print(f"Error converting DataFrame to JSON: {e}")

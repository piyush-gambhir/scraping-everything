import os
import pymysql

from utils.logger import setup_logger

logger = setup_logger(__name__)


def get_db_connection(
    host: str = os.getenv("DB_HOST"),
    port: int = int(os.getenv("DB_PORT", "3306")),
    user: str = os.getenv("DB_USER"),
    password: str = os.getenv("DB_PASSWORD"),
    database: str = os.getenv("DB_NAME"),
):
    """
    Creates and returns a new database connection and cursor

    Returns:
        tuple: (connection, cursor) - Database connection and cursor objects
    """

    db_params = {
        "host": host,
        "port": port,
        "user": user,
        "password": password,
        "database": database,
    }

    try:
        connection = pymysql.connect(**db_params)
        logger.info(f"Connected to database: {database}")
        return connection
    except pymysql.Error as e:
        logger.error(f"Failed to connect to database: {e}")
        raise

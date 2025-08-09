import logging
from logging.handlers import RotatingFileHandler, TimedRotatingFileHandler
import os
import sys
from pathlib import Path
from typing import Optional, Union
from dotenv import load_dotenv

load_dotenv()

# ANSI color codes
BLACK, RED, GREEN, YELLOW, BLUE, MAGENTA, CYAN, WHITE = range(8)
RESET_SEQ = "\033[0m"
COLOR_SEQ = "\033[1;%dm"
BOLD_SEQ = "\033[1m"

COLORS = {
    'WARNING': YELLOW,
    'INFO': GREEN,
    'DEBUG': BLUE,
    'CRITICAL': MAGENTA,
    'ERROR': RED
}


class ColoredFormatter(logging.Formatter):
    """Custom formatter that adds color to log levels for terminal output."""
    
    def __init__(self, msg: str, use_color: bool = True, datefmt: Optional[str] = None):
        super().__init__(msg, datefmt=datefmt)
        self.use_color = use_color

    def format(self, record: logging.LogRecord) -> str:
        levelname = record.levelname
        if self.use_color and levelname in COLORS:
            levelname_color = COLOR_SEQ % (30 + COLORS[levelname]) + levelname + RESET_SEQ
            record.levelname = levelname_color
        return super().format(record)


def _get_log_level() -> int:
    """Get log level from environment with fallback logic."""
    # First try LOG_LEVEL env var
    env_level = os.getenv("LOG_LEVEL", "").upper()
    if env_level and hasattr(logging, env_level):
        return getattr(logging, env_level)
    
    # Fallback to ENVIRONMENT-based logic
    environment = os.getenv("ENVIRONMENT", "production").lower()
    return logging.DEBUG if environment in ("development", "dev", "debug") else logging.INFO


def _ensure_log_directory(file_path: Union[str, Path]) -> Path:
    """Ensure the log directory exists."""
    log_path = Path(file_path)
    log_path.parent.mkdir(parents=True, exist_ok=True)
    return log_path


def setup_logger(
    name: str,
    level: Optional[int] = None,
    log_to_file: Optional[bool] = None,
    file_path: Union[str, Path] = "logs/app.log",
    max_bytes: int = 10 * 1024 * 1024,  # 10MB default
    backup_count: int = 5,
    console_format: Optional[str] = None,
    file_format: Optional[str] = None,
    use_rotating: bool = True,
    force_reconfigure: bool = False
) -> logging.Logger:
    """
    Set up and configure a logger with console and optional file output.
    
    Args:
        name: Logger name (typically __name__ or "__main__")
        level: Log level (defaults to environment-based)
        log_to_file: Enable file logging (defaults to LOG_TO_FILE env var)
        file_path: Path to log file
        max_bytes: Max file size before rotation
        backup_count: Number of backup files to keep
        console_format: Custom console log format
        file_format: Custom file log format
        use_rotating: Use RotatingFileHandler vs basic FileHandler
        force_reconfigure: Force reconfiguration even if handlers exist
        
    Returns:
        Configured logger instance
    """
    logger = logging.getLogger(name)
    
    # Handle reconfiguration
    if force_reconfigure or len(logger.handlers) == 0:
        # Clear existing handlers if forcing reconfiguration
        if force_reconfigure:
            for handler in logger.handlers[:]:
                handler.close()
                logger.removeHandler(handler)
        
        # Set log level
        if level is None:
            level = _get_log_level()
        logger.setLevel(level)
        
        # Default formats
        if console_format is None:
            console_format = "%(asctime)s - %(name)s - %(levelname)s - %(filename)s:%(lineno)d - %(message)s"
        
        if file_format is None:
            file_format = "%(asctime)s - %(name)s - %(levelname)s - %(filename)s:%(lineno)d - %(funcName)s() - %(message)s"
        
        # Console handler with color support
        console_formatter = ColoredFormatter(
            console_format,
            use_color=sys.stderr.isatty(),  # More reliable than os.isatty(2)
            datefmt="%Y-%m-%d %H:%M:%S"
        )
        
        console_handler = logging.StreamHandler(sys.stderr)
        console_handler.setFormatter(console_formatter)
        console_handler.setLevel(level)
        logger.addHandler(console_handler)
        
        # File handler (if enabled)
        if log_to_file is None:
            log_to_file = os.getenv("LOG_TO_FILE", "false").lower() in ("true", "1", "yes")
        
        if log_to_file:
            log_path = _ensure_log_directory(file_path)
            
            file_formatter = logging.Formatter(
                file_format,
                datefmt="%Y-%m-%d %H:%M:%S"
            )
            
            if use_rotating:
                file_handler = RotatingFileHandler(
                    log_path,
                    maxBytes=max_bytes,
                    backupCount=backup_count,
                    encoding='utf-8'
                )
            else:
                file_handler = logging.FileHandler(log_path, encoding='utf-8')
            
            file_handler.setFormatter(file_formatter)
            file_handler.setLevel(level)
            logger.addHandler(file_handler)
        
        # Prevent propagation to root logger
        logger.propagate = False
    
    return logger


def get_logger(name: str = "__main__") -> logging.Logger:
    """
    Convenience function to get a logger with default configuration.
    
    Args:
        name: Logger name (defaults to "__main__")
        
    Returns:
        Configured logger instance
    """
    return setup_logger(name)


def set_global_log_level(level: Union[int, str]) -> None:
    """
    Update log level for all existing loggers created by setup_logger.
    
    Args:
        level: New log level (int or string like 'DEBUG', 'INFO', etc.)
    """
    if isinstance(level, str):
        level = getattr(logging, level.upper())
    
    # Update all existing loggers
    for logger_name in logging.getLogger().manager.loggerDict:
        logger = logging.getLogger(logger_name)
        if logger.handlers:  # Only update loggers that have been configured
            logger.setLevel(level)
            for handler in logger.handlers:
                handler.setLevel(level)


# Example usage functions for common patterns
def setup_main_logger(**kwargs) -> logging.Logger:
    """Convenience function for main application logger."""
    return setup_logger("__main__", **kwargs)


def setup_module_logger(module_name: str = None, **kwargs) -> logging.Logger:
    """Convenience function for module-specific loggers."""
    if module_name is None:
        # Get the calling module's name
        import inspect
        frame = inspect.currentframe().f_back
        module_name = frame.f_globals.get('__name__', '__main__')
    
    return setup_logger(module_name, **kwargs)
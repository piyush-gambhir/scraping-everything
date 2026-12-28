from elasticapm.contrib.starlette import make_apm_client
from utils.logger import setup_logger

logger = setup_logger(__name__)

apm_client = None 


def initialize_apm_client(
    service_name: str = None,
    secret_token: str = None,
    server_url: str = None,
    environment: str = None,
):
    """
    Initialize Elastic APM client with given parameters or from configuration file.
    :param service_name: Name of the service (useful for APM UI)
    :param server_url: APM server URL
    :param environment: Application environment (e.g., production, staging)
    :param secret_token: APM secret token, if required for authentication
    :return: Configured APM client
    """
    global apm_client
    try:
        if apm_client is None:
            config = {
                "SERVICE_NAME": service_name, "SECRET_TOKEN": secret_token,
                "SERVER_URL": server_url, "ENVIRONMENT": environment,
            }
            apm_client = make_apm_client({k: v for k, v in config.items() if v is not None})
            logger.info("Elastic APM initialized successfully.")
        return apm_client
    except Exception as e:
        logger.error(f"Failed to initialize Elastic APM: {e}")
        return None

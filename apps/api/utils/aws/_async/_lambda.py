import json
from utils.aws._async.boto_client_manager import BotoClientManager
from utils.logger import setup_logger

logger = setup_logger(__name__)

lambda_client_manager = BotoClientManager("lambda")


async def invoke_lambda(function_name, payload, invocation_type="RequestResponse"):
    """Invoke another Lambda function asynchronously."""
    lambda_client = await lambda_client_manager.get_client()
    try:
        logger.debug(
            f"Invoking Lambda function: {function_name} with payload: {payload}"
        )
        response = await lambda_client.invoke(
            FunctionName=function_name,
            InvocationType=invocation_type,
            Payload=json.dumps(payload),
        )

        if invocation_type == "RequestResponse":
            # Read and decode the response payload
            payload_data = await response["Payload"].read()
            payload_str = payload_data.decode("utf-8")
            response_payload = json.loads(payload_str)

            logger.debug(f"Lambda response payload: {response_payload}")

            if response["StatusCode"] != 200:
                logger.error(
                    f"Lambda function {function_name} returned an error: {response_payload}"
                )
                return {
                    "status": "error",
                    "error": response_payload.get("errorMessage", "Unknown error"),
                    "status_code": response["StatusCode"],
                }
            return {
                "status": "success",
                "response": response_payload,
                "status_code": response["StatusCode"],
            }

    except Exception as e:
        logger.error(f"Error invoking Lambda function {function_name}: {e}")
        return {"status": "error", "error": str(e)}


async def list_lambda_functions():
    """List all Lambda functions in the account.

    Returns:
        dict: List of Lambda functions and metadata.
    """
    lambda_client = await lambda_client_manager.get_client()
    try:
        logger.debug("Listing all Lambda functions...")
        functions = []
        paginator = lambda_client.get_paginator("list_functions")
        async for page in paginator.paginate():
            functions.extend(page["Functions"])
        logger.debug(f"Successfully retrieved {len(functions)} Lambda functions.")
        return {"status": "success", "functions": functions}
    except Exception as e:
        logger.error(f"Error listing Lambda functions: {e}")
        return {"status": "error", "error": str(e)}


async def update_lambda_configuration(
    function_name, environment_variables=None, memory_size=None, timeout=None
):
    """Update the configuration of a Lambda function.

    Args:
        function_name (str): Name of the Lambda function to update.
        environment_variables (dict, optional): Environment variables to update.
        memory_size (int, optional): Memory size in MB.
        timeout (int, optional): Timeout in seconds.

    Returns:
        dict: Response from the Lambda update operation.
    """
    lambda_client = await lambda_client_manager.get_client()
    update_kwargs = {"FunctionName": function_name}
    if environment_variables:
        update_kwargs["Environment"] = {"Variables": environment_variables}
    if memory_size:
        update_kwargs["MemorySize"] = memory_size
    if timeout:
        update_kwargs["Timeout"] = timeout

    try:
        logger.info(
            f"Updating Lambda function {function_name} with parameters: {update_kwargs}"
        )
        response = await lambda_client.update_function_configuration(**update_kwargs)
        logger.info(f"Lambda function {function_name} updated successfully.")
        return {"status": "success", "response": response}
    except Exception as e:
        logger.error(f"Error updating Lambda function {function_name}: {e}")
        return {"status": "error", "error": str(e)}


async def delete_lambda_function(function_name):
    """Delete a Lambda function.

    Args:
        function_name (str): Name of the Lambda function to delete.

    Returns:
        dict: Response from the Lambda delete operation.
    """
    lambda_client = await lambda_client_manager.get_client()
    try:
        logger.info(f"Deleting Lambda function: {function_name}")
        response = await lambda_client.delete_function(FunctionName=function_name)
        logger.info(f"Lambda function {function_name} deleted successfully.")
        return {"status": "success", "response": response}
    except Exception as e:
        logger.error(f"Error deleting Lambda function {function_name}: {e}")
        return {"status": "error", "error": str(e)}

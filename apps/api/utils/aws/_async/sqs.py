import json
from utils.aws._async.boto_client_manager import BotoClientManager

from utils.logger import setup_logger

logger = setup_logger(__name__)


async def push_message_to_sqs(
    queue_url,
    message_body,
    delay_seconds=0,
    message_group_id=None,
    message_deduplication_id=None,
):
    """
    Send a message to an SQS queue.

    :param queue_url: The URL of the SQS queue.
    :param message_body: The message body to send to the queue.
    :param delay_seconds: Optional. Delay in seconds before the message is delivered (default is 0).
    :param message_group_id: Optional. Required for FIFO queues, defines the group of the message.
    :param message_deduplication_id: Optional. Required for FIFO queues, defines the deduplication ID of the message.
    :return: True if the message was sent successfully, False otherwise.
    """
    sqs_client_manager = BotoClientManager("sqs")
    sqs_client = await sqs_client_manager.get_client()

    if not sqs_client:
        logger.error("Failed to create SQS client")
        return False

    try:
        # Serialize message_body if it's a dictionary
        if isinstance(message_body, dict):
            message_body = json.dumps(message_body)

        send_params = {
            "QueueUrl": queue_url,
            "MessageBody": message_body,
            "DelaySeconds": delay_seconds,
        }

        # If message_group_id is provided, it's a FIFO queue, add MessageGroupId
        if message_group_id:
            send_params["MessageGroupId"] = message_group_id

        if message_deduplication_id:
            send_params["MessageDeduplicationId"] = message_deduplication_id

        logger.info(
            "Sending message to SQS queue '%s' with delay of %d seconds",
            queue_url,
            delay_seconds,
        )
        response = await sqs_client.send_message(**send_params)
        logger.info(
            "Message sent successfully. MessageId: %s", response.get("MessageId")
        )
        return True
    except Exception as e:
        logger.error(f"An error occurred while sending message to SQS: {e}")
        return False


async def receive_messages_from_sqs(queue_url, max_messages=1, wait_time_seconds=0):
    """
    Receive messages from an SQS queue.

    :param queue_url: The URL of the SQS queue.
    :param max_messages: Optional. Maximum number of messages to receive (default is 1).
    :param wait_time_seconds: Optional. Time to wait for messages in seconds (default is 0).
    :return: List of received messages, or None if an error occurs.
    """
    sqs_client_manager = BotoClientManager("sqs")
    sqs_client = await sqs_client_manager.get_client()

    if not sqs_client:
        logger.error("Failed to create SQS client")
        return None

    try:
        logger.info(
            "Receiving messages from SQS queue '%s' (max: %d, wait: %ds)",
            queue_url,
            max_messages,
            wait_time_seconds,
        )
        response = await sqs_client.receive_message(
            QueueUrl=queue_url,
            MaxNumberOfMessages=max_messages,
            WaitTimeSeconds=wait_time_seconds,
            MessageAttributeNames=["All"],
        )
        messages = response.get("Messages", [])
        logger.info("Received %d messages from queue", len(messages))
        return messages
    except Exception as e:
        logger.error(f"An error occurred while receiving messages from SQS: {e}")
        return None

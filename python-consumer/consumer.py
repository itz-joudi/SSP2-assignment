"""South Park message consumer.

Listens to the `southpark_messages` queue (bound to the `southpark` topic
exchange) and prints every message it receives to the console.
"""

import json
import os
import signal
import sys
import time
from datetime import datetime, timezone

import pika
from pika.exceptions import AMQPConnectionError

RABBITMQ_URL = os.getenv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")
EXCHANGE = os.getenv("RABBITMQ_EXCHANGE", "southpark")
QUEUE = os.getenv("RABBITMQ_QUEUE", "southpark_messages")
BINDING_KEY = os.getenv("RABBITMQ_BINDING_KEY", "messages.#")


def connect(attempts: int = 30, delay: float = 2.0) -> pika.BlockingConnection:
    """Connect to RabbitMQ, retrying while the broker is starting up."""
    params = pika.URLParameters(RABBITMQ_URL)
    for attempt in range(1, attempts + 1):
        try:
            return pika.BlockingConnection(params)
        except AMQPConnectionError as exc:
            print(f"RabbitMQ not ready (attempt {attempt}/{attempts}): {exc!r}")
            time.sleep(delay)
    sys.exit("Could not connect to RabbitMQ, giving up.")


def setup_topology(channel) -> None:
    """Declare the same exchange/queue/binding as the Go API (idempotent)."""
    channel.exchange_declare(exchange=EXCHANGE, exchange_type="topic", durable=True)
    channel.queue_declare(queue=QUEUE, durable=True)
    channel.queue_bind(queue=QUEUE, exchange=EXCHANGE, routing_key=BINDING_KEY)
    channel.basic_qos(prefetch_count=1)


def format_message(routing_key: str, payload: dict) -> str:
    """Turn a message payload into a single console line."""
    timestamp = payload.get("created_at") or datetime.now(timezone.utc).isoformat()
    try:
        timestamp = datetime.fromisoformat(timestamp.replace("Z", "+00:00")).strftime("%Y-%m-%d %H:%M:%S")
    except ValueError:
        pass
    author = payload.get("author", "Unknown")
    body = payload.get("body", "")
    return f"[{timestamp}] {author} ({routing_key}): \"{body}\""


def on_message(channel, method, _properties, body: bytes) -> None:
    try:
        payload = json.loads(body)
        if not isinstance(payload, dict):
            raise ValueError("payload is not a JSON object")
    except (json.JSONDecodeError, UnicodeDecodeError, ValueError) as exc:
        print(f"Dropping invalid message ({exc}): {body!r}")
        channel.basic_nack(delivery_tag=method.delivery_tag, requeue=False)
        return

    print(format_message(method.routing_key, payload))
    channel.basic_ack(delivery_tag=method.delivery_tag)


def main() -> None:
    connection = connect()
    channel = connection.channel()
    setup_topology(channel)

    # Stop consuming cleanly on `docker stop` (SIGTERM) or Ctrl+C.
    signal.signal(signal.SIGTERM, lambda *_: channel.stop_consuming())

    channel.basic_consume(queue=QUEUE, on_message_callback=on_message)
    print(f"Listening on queue '{QUEUE}' (exchange '{EXCHANGE}', binding '{BINDING_KEY}'). Waiting for messages...")

    try:
        channel.start_consuming()
    except KeyboardInterrupt:
        channel.stop_consuming()
    finally:
        connection.close()
        print("Consumer stopped.")


if __name__ == "__main__":
    main()

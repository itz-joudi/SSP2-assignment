# South Park Messaging System (SSP2)

**Author:** Joudi Mohamad, **Course:** SSP2 (Go & Python)

A small distributed microservice application that lets South Park characters send and receive messages asynchronously.

| Component | Technology | Role |
|---|---|---|
| `go-api` | Go (Hexagonal Architecture) | Exposes `POST /messages` and publishes messages to RabbitMQ |
| `rabbitmq` | RabbitMQ 3.13 (Docker) | The South Park "mailbox": stores messages until they are consumed |
| `python-consumer` | Python + `pika` | Listens to the `southpark_messages` queue and prints messages to the console |
| `message-sender` | Python (stdlib only) | Timed script that sends a random South Park quote every 3 seconds |

## Architecture

```mermaid
flowchart LR
    S[message-sender<br/>timed script] -- "POST /messages" --> H
    C[curl / Postman] -- "POST /messages" --> H

    subgraph go-api [Go API - Hexagonal Architecture]
        H[HTTP adapter<br/>driving] --> P1((MessageService<br/>port))
        P1 --> A[app<br/>MessageService]
        A --> D[domain<br/>Message]
        A --> P2((MessagePublisher<br/>port))
        P2 --> R[RabbitMQ adapter<br/>driven]
    end

    R -- "routing key<br/>messages.cartman" --> X{{exchange 'southpark'<br/>type: topic}}
    X -- "binding<br/>messages.#" --> Q[(queue<br/>southpark_messages)]
    Q --> PC[python-consumer<br/>prints to console]
```

### Hexagonal Architecture (Ports and Adapters)

```
go-api/
├─ cmd/api/main.go                     composition root (wires everything together)
└─ internal/
   ├─ domain/message.go                Message entity, validation rules, topic naming
   ├─ ports/ports.go                   interfaces: MessageService (in), MessagePublisher (out)
   ├─ app/message_service.go           use case "send message"
   └─ adapters/
      ├─ http/handler.go               driving adapter: HTTP -> MessageService
      └─ rabbitmq/publisher.go         driven adapter: MessagePublisher -> RabbitMQ
```

| Layer | Responsibility | Depends on |
|---|---|---|
| **domain** | The `Message` entity and its business rules (author and body required, body ≤ 280 characters, topic name) | nothing |
| **ports** | Interfaces that describe *what* the core needs and offers | domain |
| **app** | Use case: validate the message through the domain, then publish it through the `MessagePublisher` port | domain, ports |
| **adapters** | Technology-specific code: HTTP (in) and RabbitMQ (out) | ports, domain, app (for error types) |
| **cmd/api** | Composition root: creates the RabbitMQ adapter and **injects** it into the app service | everything |

All dependencies point **inward**. The application core (`domain` + `app`) does not import anything from RabbitMQ or `net/http`. RabbitMQ is injected through the `MessagePublisher` port, so it can be replaced (for example by Kafka, or by a fake in unit tests) without changing the core. The unit tests in `app` and `adapters/http` do exactly that.

### Topic-based routing

Messages are not sent straight to a queue. They go through a **topic exchange**:

- Exchange: `southpark` (type `topic`, durable)
- Routing key per message: `messages.<author>`, for example `messages.cartman`, `messages.kenny` or `messages.mr__garrison`
- Queue `southpark_messages` (durable) is bound with the pattern **`messages.#`**, so it receives the messages of every character.

This makes it easy to add a new consumer that only wants a subset of the messages. For example, a "Cartman-only" queue would bind with `messages.cartman`, and nothing in the Go API has to change.

Messages are published as persistent JSON:

```json
{
  "id": "a75c2153781b1353",
  "author": "Cartman",
  "body": "Respect my authoritah!",
  "created_at": "2026-11-14T17:14:22.502Z"
}
```

## Running

Requirements: Docker Desktop (with Docker Compose).

```bash
docker compose up --build
```

This starts all four services. RabbitMQ gets a health check, and the API and consumer wait until RabbitMQ is healthy. Within a few seconds the timed sender starts posting quotes, and the consumer output looks like this:

```
southpark-consumer  | [2026-11-14 17:14:12] Stan (messages.stan): "Oh my God, they killed Kenny!"
southpark-consumer  | [2026-11-14 17:14:15] Kyle (messages.kyle): "You bastards!"
southpark-consumer  | [2026-11-14 17:14:22] Cartman (messages.cartman): "Respect my authoritah!"
```

To show only the consumer's output: `docker compose logs -f python-consumer`

To stop everything: `docker compose down`

| URL | Description |
|---|---|
| http://localhost:8080/messages | API endpoint (POST) |
| http://localhost:8080/health | Health check |
| http://localhost:15672 | RabbitMQ management UI (user `guest`, password `guest`) |

## API

### `POST /messages`

Request:

```json
{ "author": "Cartman", "body": "Respect my authoritah!" }
```

| Situation | Status | Response |
|---|---|---|
| Valid message | `202 Accepted` | the created message (id, author, body, created_at) |
| Malformed JSON / empty body | `400 Bad Request` | `{"error":"invalid JSON"}` |
| Missing / empty `author` or `body` | `400 Bad Request` | `{"error":"field 'body' is required"}` |
| Field with wrong type or unknown field | `400 Bad Request` | descriptive error |
| Body longer than 280 characters | `400 Bad Request` | `{"error":"field 'body' must be at most 280 characters"}` |
| Method other than POST | `405 Method Not Allowed` | `{"error":"method not allowed, use POST"}` |
| RabbitMQ unreachable | `503 Service Unavailable` | `{"error":"message broker unavailable, try again later"}` |

`202 Accepted` is used because the message is accepted for asynchronous processing. It has not been "handled" yet at that point.

### Examples

curl (bash):

```bash
curl -i -X POST http://localhost:8080/messages \
  -H "Content-Type: application/json" \
  -d '{"author":"Cartman","body":"Respect my authoritah!"}'

# invalid JSON -> 400
curl -i -X POST http://localhost:8080/messages -H "Content-Type: application/json" -d '{"author":"Cartman",'

# missing field -> 400
curl -i -X POST http://localhost:8080/messages -H "Content-Type: application/json" -d '{"author":"Kenny"}'
```

PowerShell:

```powershell
Invoke-RestMethod -Uri http://localhost:8080/messages -Method Post `
  -ContentType 'application/json' `
  -Body '{"author":"Cartman","body":"Respect my authoritah!"}'
```

## Reliability features

- **Mailbox behaviour**: the queue and messages are durable. Stop the consumer (`docker compose stop python-consumer`) and messages pile up in the queue (visible in the management UI). Start it again (`docker compose start python-consumer`) and they are all delivered.
- **Manual acknowledgements**: the consumer only acks a message after printing it. Invalid payloads are rejected (`nack`, no requeue) instead of crashing the consumer.
- **Startup retries**: the API and consumer retry the connection while RabbitMQ is still starting.
- **Reconnect**: if RabbitMQ restarts, the API reconnects automatically on the next publish. Requests during the outage get a clean `503`.
- **Graceful shutdown** of the Go API and the consumer on `SIGTERM` (`docker compose down`).

## Tests

The Go project has unit tests for every layer: domain validation, the app service with a fake publisher, and the HTTP adapter with a fake service and `httptest`.

```bash
cd go-api
go test ./...
```

The tests also run during `docker compose up --build` (in the Go build stage), so a broken build never starts.

## Configuration

All services are configured through environment variables (set in `docker-compose.yml`):

| Variable | Default | Used by |
|---|---|---|
| `RABBITMQ_URL` | `amqp://guest:guest@localhost:5672/` | go-api, python-consumer |
| `RABBITMQ_EXCHANGE` | `southpark` | go-api, python-consumer |
| `RABBITMQ_QUEUE` | `southpark_messages` | go-api, python-consumer |
| `RABBITMQ_BINDING_KEY` | `messages.#` | go-api, python-consumer |
| `HTTP_ADDR` | `:8080` | go-api |
| `API_URL` | `http://localhost:8080` | message-sender |
| `SEND_INTERVAL_SECONDS` | `3` | message-sender |

## Assignment checklist

| Criterion | Where |
|---|---|
| Clean architecture (app, domain, ports, adapters) | `go-api/internal/{domain,ports,app,adapters}`, wired in `go-api/cmd/api/main.go` |
| Messages reach RabbitMQ via a queue, topic related | `go-api/internal/adapters/rabbitmq/publisher.go`: topic exchange `southpark`, routing key `messages.<author>`, queue `southpark_messages` |
| Python consumer receives and prints messages | `python-consumer/consumer.py` |
| Documentation | this README |
| Timed script sending random South Park messages | `message-sender/sender.py` |
| `docker compose up --build` | `docker-compose.yml` |

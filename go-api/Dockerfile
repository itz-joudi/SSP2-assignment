# --- Build stage ---
FROM golang:1.23-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go test ./... && CGO_ENABLED=0 go build -o /out/api ./cmd/api

# --- Runtime stage ---
FROM alpine:3.20
RUN adduser -D -H appuser
COPY --from=build /out/api /usr/local/bin/api
USER appuser
EXPOSE 8080
ENTRYPOINT ["api"]

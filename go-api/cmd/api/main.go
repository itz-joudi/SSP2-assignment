// Command api is the composition root of the Go API. It reads the
// configuration, creates the adapters, injects them into the application
// core, and starts the HTTP server.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpadapter "southpark/api/internal/adapters/http"
	"southpark/api/internal/adapters/rabbitmq"
	"southpark/api/internal/app"
)

func main() {
	// Driven adapter: RabbitMQ publisher.
	publisher, err := rabbitmq.NewPublisher(rabbitmq.Config{
		URL:        getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
		Exchange:   getEnv("RABBITMQ_EXCHANGE", "southpark"),
		Queue:      getEnv("RABBITMQ_QUEUE", "southpark_messages"),
		BindingKey: getEnv("RABBITMQ_BINDING_KEY", "messages.#"),
	}, 30, 2*time.Second)
	if err != nil {
		log.Fatalf("could not start publisher: %v", err)
	}
	defer publisher.Close()

	// Application core, with the publisher injected through its port.
	service := app.NewMessageService(publisher)

	// Driving adapter: HTTP.
	handler := httpadapter.NewHandler(service)

	server := &http.Server{
		Addr:              getEnv("HTTP_ADDR", ":8080"),
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("South Park API listening on %s", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	// Graceful shutdown on Ctrl+C / docker stop.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

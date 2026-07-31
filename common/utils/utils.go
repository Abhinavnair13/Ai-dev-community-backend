package utils

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// WaitForTermination blocks until an interrupt signal is received, then
// gracefully shuts down the provided HTTP server.
func WaitForTermination(srv *http.Server) <-chan struct{} {
	terminate := make(chan struct{})
	go func() {
		sigint := make(chan os.Signal, 1)
		signal.Notify(sigint, os.Interrupt, syscall.SIGTERM)
		<-sigint
		log.Println("Interrupt signal received, shutting down gracefully...")

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("Error during shutdown: %v\n", err)
		}
		close(terminate)
	}()
	return terminate
}

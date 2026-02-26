package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/user/miniterminal/auth"
	"github.com/user/miniterminal/transport"
	"github.com/user/miniterminal/web"
)

func main() {
	port := flag.Int("port", 8080, "HTTP listen port")
	flag.Parse()

	auth.Init()

	tracker := transport.NewTracker()

	mux := http.NewServeMux()

	// Public route
	mux.Handle("/login", auth.LoginHandler())

	// Protected routes
	mux.Handle("/ws", auth.Middleware(transport.HandleWebSocket(tracker)))
	mux.Handle("/", auth.Middleware(web.Handler()))

	addr := fmt.Sprintf(":%d", *port)
	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	// Graceful shutdown
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("miniterminal listening on http://localhost%s", addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-done
	log.Println("shutting down...")

	tracker.CloseAll()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("server shutdown: %v", err)
	}
	log.Println("bye")
}

// Command school-monitor runs SchoolOS as a normal web server (locally or in Docker).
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

	"school-monitor/app"
	"school-monitor/db"
)

func main() {
	a, err := app.New()
	if err != nil {
		log.Fatal(err)
	}

	srv := &http.Server{
		Addr:    ":" + a.Config.Port,
		Handler: a.Handler,
		// Timeouts stop slow or stuck clients from holding connections forever.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("%s running at http://localhost:%s", a.Config.AppName, a.Config.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	// Graceful shutdown: on Ctrl+C or "docker stop", finish requests in progress first.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	db.DB.Close()
}

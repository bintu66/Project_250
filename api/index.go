// Package handler is the Vercel entry point. Vercel runs Go as serverless
// functions: instead of a long-running server it calls Handler for each request.
// vercel.json sends every path here, and the same router as main.go serves it.
package handler

import (
	"log"
	"net/http"
	"sync"

	"school-monitor/app"
)

var (
	once     sync.Once
	instance *app.App
	setupErr error
)

// Handler is called by Vercel for every request. The app (database pool,
// templates, migrations) is set up once per warm instance and then reused.
func Handler(w http.ResponseWriter, r *http.Request) {
	once.Do(func() {
		instance, setupErr = app.New()
		if setupErr != nil {
			log.Printf("startup failed: %v", setupErr)
		}
	})
	if setupErr != nil {
		http.Error(w, "The server is not configured correctly. Check the environment variables in the Vercel dashboard.", http.StatusInternalServerError)
		return
	}
	instance.Handler.ServeHTTP(w, r)
}

// Package handler is for vercel. vercel calls Handler for every request
// (no long running server). vercel.json sends all urls here.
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

// app is made once per warm instance and then reused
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

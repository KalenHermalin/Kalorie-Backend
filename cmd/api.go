package main

import (
	"fmt"
	"log/slog"
	"main/internal/handlers"
	"main/internal/middlewares"
	"main/internal/models"
	"net/http"
	"time"

	"firebase.google.com/go/v4/auth"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type application struct {
	config             config
	authHandler        handlers.AuthHandler
	llmHandler         handlers.LLMHandler
	systemHandler      handlers.SystemHandler
	userHandler        handlers.UserHandler
	exerciseHandler    handlers.ExerciseHandler
	waitlistHandler    handlers.WaitlistHandler
	firebaseAuthClient *auth.Client
	authLookup         models.AuthLookUp
}

type config struct {
	addr           string
	allowedOrigins []string
}

func (app *application) mount() http.Handler {
	mux := chi.NewRouter()
	logger := slog.Default()
	mux.Use(middleware.RequestID)
	mux.Use(middleware.RealIP)
	mux.Use(middlewares.RequestLogger(logger))
	mux.Use(middleware.Recoverer)
	mux.Use(middleware.Timeout(time.Minute))
	mux.Use(middlewares.CORS(app.config.allowedOrigins))

	mux.Get("/system/health", app.systemHandler.HealthHandler)
	mux.Post("/waitlist", handlers.Handle(app.waitlistHandler.RemindMe))
	mux.Route("/auth", func(r chi.Router) {
		r.Post("/login", handlers.Handle(app.authHandler.HandleLoginSignup))
		r.Group(func(r chi.Router) {
			r.Use(middlewares.Auth(app.firebaseAuthClient, app.authLookup))
			r.Delete("/account", handlers.Handle(app.authHandler.HandleDeleteUser))

		})
	})
	mux.Route("/v1", func(r chi.Router) {
		r.Use(middlewares.Auth(app.firebaseAuthClient, app.authLookup))

		r.Put("/settings/sync", handlers.Handle(app.userHandler.EgressSyncSettings))
		r.Get("/settings/sync", handlers.Handle(app.userHandler.IngressSyncSettings))

		r.Put("/weight-logs/sync", handlers.Handle(app.userHandler.EgressSyncWeightLogs))
		r.Get("/weight-logs/sync", handlers.Handle(app.userHandler.IngressSyncWeightLogs))

		r.Put("/food-logs/sync", handlers.Handle(app.userHandler.EgressSyncFoodLogs))
		r.Get("/food-logs/sync", handlers.Handle(app.userHandler.IngressSyncFoodLogs))

		r.Put("/exercise-logs/sync", handlers.Handle(app.userHandler.EgressSyncExerciseLogs))
		r.Get("/exercise-logs/sync", handlers.Handle(app.userHandler.IngressSyncExerciseLogs))

		r.Get("/exercises/search", handlers.Handle(app.exerciseHandler.SearchExercisesWithFuzzy))

		r.Put("/workout-templates/sync", handlers.Handle(app.userHandler.EgressSyncWorkoutTemplates))
		r.Get("/workout-templates/sync", handlers.Handle(app.userHandler.IngressSyncWorkoutTemplates))

		r.Post("/analyze/food", handlers.Handle(app.llmHandler.AnalyzeFoodHandler))
		r.Post("/analyze/label", handlers.Handle(app.llmHandler.AnalyzeLabelHandler))
	})
	return mux
}

func (app *application) run(mux http.Handler) error {
	serv := &http.Server{
		Addr:         app.config.addr,
		Handler:      mux,
		WriteTimeout: time.Second * 30,
		ReadTimeout:  time.Second * 10,
		IdleTimeout:  time.Minute,
	}
	fmt.Printf("Server has started and is listening at %s\n", app.config.addr)
	return serv.ListenAndServe()
}

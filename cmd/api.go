package main

import (
	"fmt"
	"log"
	"log/slog"
	"main/internal/adminui"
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
	adminHandler       handlers.AdminHandler
	revenueCatHandler  *handlers.RevenueCatHandler
	firebaseAuthClient *auth.Client
	authLookup         models.AuthLookUp
}

type config struct {
	addr           string
	allowedOrigins []string
	adminPassword  []byte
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
	mux.Post("/revenuecat", handlers.Handle(app.revenueCatHandler.RevenueCatWebhook))
	mux.Route("/auth", func(r chi.Router) {
		r.Post("/login", handlers.Handle(app.authHandler.HandleLoginSignup))
		r.Group(func(r chi.Router) {
			r.Use(middlewares.Auth(app.firebaseAuthClient, app.authLookup))
			r.Delete("/account", handlers.Handle(app.authHandler.HandleDeleteUser))
		})
	})
	mux.Route("/v1", func(r chi.Router) {
		r.Use(middlewares.Auth(app.firebaseAuthClient, app.authLookup))
		r.Post("/me/entitlement/refresh", handlers.Handle(app.revenueCatHandler.RefreshEntitlements))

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

	subFS, err := adminui.StaticFS()
	if err != nil {
		log.Fatal(err)
	}
	fileServer := http.StripPrefix("/admin/", http.FileServer(http.FS(subFS)))

	// Wrap it to inject the required headers before serving
	adminHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Cache-Control", "no-store")
		fileServer.ServeHTTP(w, r)
	})

	mux.Route("/admin", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(middlewares.AdminAuth(app.config.adminPassword))
			r.Get("/exercises", handlers.Handle(app.adminHandler.GetExercises))
			r.Post("/exercises", handlers.Handle(app.adminHandler.CreateExercise))
			r.Put("/exercises/{id}", handlers.Handle(app.adminHandler.UpdateExercise))
		})
		r.Get("/", func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path == "/admin" {
				http.Redirect(w, req, "/admin/", http.StatusMovedPermanently)
				return
			}
			adminHandler.ServeHTTP(w, req)
		})
		r.Get("/*", adminHandler)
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

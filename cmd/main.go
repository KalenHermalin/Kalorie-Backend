package main

import (
	"context"
	"log"
	"log/slog"
	"main/internal/database"
	"main/internal/handlers"
	"main/internal/llm"
	"main/internal/middlewares"
	"main/internal/service"
	"main/internal/store"
	"main/internal/utils"
	"os"

	firebase "firebase.google.com/go/v4"
	_ "github.com/lib/pq" // The underscore is required
	"google.golang.org/api/option"
)

func main() {
	model, ok := os.LookupEnv("LLM_MODEL")
	if !ok {

		slog.Error("Error: Missing env variable", "key", "LLM_MODEL")
		os.Exit(1)
	}
	handler := slog.NewJSONHandler(os.Stdout, nil)
	logger := slog.New(handler)
	slog.SetDefault(logger)
	// Setting Up LLM Provider, Service and Handler
	geminiApiKey, ok := os.LookupEnv("GEMINI_API_KEY")
	if !ok {
		slog.Error("Error: Missing env variable", "key", "GEMINI_API_KEY")
		os.Exit(1)

	}

	gemini, err := llm.NewGeminiProvider(context.Background(), geminiApiKey, model)
	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
	db := database.ConnectDatabase()
	userStore := store.NewPostgressUserStore(db)
	llmService := service.NewLLMService(gemini, userStore, 3)
	llmHandler := handlers.NewLLMHandler(*llmService)
	// Setting up User Store, Service and Handler

	remindStore := store.NewRemindMeStore(db)

	firebaseServiceAccount, ok := os.LookupEnv("FIREBASE_SERVICE_ACCOUNT_JSON")
	if !ok {

		slog.Error("Error: Missing env variable", "key", "FIREBASE_SERVICE_ACCOUNT_JSON")
		os.Exit(1)
	}
	opt := option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(firebaseServiceAccount))

	firebaseClient, err := firebase.NewApp(context.Background(), nil, opt)
	if err != nil {
		slog.Error("Error Initializng the firebase client", "error", err)
		os.Exit(1)
	}
	authClient, err := firebaseClient.Auth(context.Background())
	if err != nil {
		slog.Error("Error: creating auth client", "error", err)
		os.Exit(1)
	}
	authStore := store.NewPostgressAuthStore(db)
	authService := service.NewAuthService(authStore, authClient)
	authHandler := handlers.NewAuthHandler(*authService)
	// Setting Up User Handler
	userService := service.NewUserService(userStore)
	userHandler := handlers.NewUserHandler(*userService)

	// Setting Up ExerciseDB
	exerciseStore := store.NewPostgressExerciseStore(db)
	exerciseService := service.NewExerciseService(exerciseStore)
	exerciseHandler := handlers.NewExerciseHandler(*exerciseService)

	// RevenueCat
	revenueCatProjectId, ok := os.LookupEnv("REVENUECAT_PROJECT_ID")
	if !ok {

		slog.Error("Error: Missing env variable", "key", "REVENUECAT_PROJECT_ID")
		os.Exit(1)
	}
	revenueCatEntitlementId, ok := os.LookupEnv("REVENUECAT_ENTITLEMENT_ID")
	if !ok {

		slog.Error("Error: Missing env variable", "key", "REVENUECAT_ENTITLEMENT_ID")
		os.Exit(1)
	}
	revenueCatAPI, ok := os.LookupEnv("REVENUECAT_API_KEY")
	if !ok {

		slog.Error("Error: Missing env variable", "key", "REVENUECAT_API_KEY")
		os.Exit(1)
	}
	revenueCatWebhookSecret, ok := os.LookupEnv("REVENUECAT_WEBHOOK_SECRET")
	if !ok || utils.CheckValidString(revenueCatWebhookSecret) != nil {

		slog.Error("Error: Missing env variable", "key", "REVENUECAT_API_KEY")
		os.Exit(1)
	}
	revenueCatService := service.NewRevenueCatService("https://api.revenuecat.com/v2", revenueCatProjectId, revenueCatEntitlementId, revenueCatAPI, userStore)
	revenueCatHandler := handlers.NewRevenueCatHandler(revenueCatService, revenueCatWebhookSecret)
	// Setting up System
	systemHandler := handlers.NewSystemHander()
	// Setting up Waitlist Handler
	waitlistHandler := handlers.NewWaitlistHandler(remindStore)
	// Setting up Admin Handler
	adminHandler := handlers.NewAdminHandler(*exerciseService)
	addr, ok := os.LookupEnv("PORT")
	if !ok {
		slog.Error("Error: Missing env variable", "key", "PORT")
		os.Exit(1)
	}
	allowedOrigins := middlewares.ParseAllowedOrigins(os.Getenv("CORS_ALLOWED_ORIGINS"))
	adminPassword, ok := os.LookupEnv("ADMIN_PASSWORD")
	if !ok {
		slog.Error("Error: Missing env variable", "key", "ADMIN_PASSWORD")
		os.Exit(1)
	}
	// Initalizing Application
	app := application{
		config: config{
			addr:           "0.0.0.0:" + addr,
			allowedOrigins: allowedOrigins,
			adminPassword:  []byte(adminPassword),
		},
		authHandler:        *authHandler,
		llmHandler:         *llmHandler,
		systemHandler:      *systemHandler,
		userHandler:        *userHandler,
		exerciseHandler:    *exerciseHandler,
		waitlistHandler:    *waitlistHandler,
		adminHandler:       *adminHandler,
		revenueCatHandler:  revenueCatHandler,
		firebaseAuthClient: authClient,

		authLookup: authService,
	}
	// Running Application
	mux := app.mount()
	log.Fatal(app.run(mux))
}

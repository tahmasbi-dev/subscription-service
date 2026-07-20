package main

import (
	"context"
	"log"

	"github.com/joho/godotenv"
	"go.uber.org/fx"

	"subscription-service/internal/fxmodule"
)

// @title           Subscription Service API
// @version         1.0
// @description     API for managing membership plans and subscriptions.
// @description     Authentication is handled by the API Gateway, which sets X-User-ID and X-User-Roles headers.
// @termsOfService  https://example.com/terms

// @contact.name   Support
// @contact.email  support@example.com

// @host      localhost:8080
// @BasePath  /api/v1
// @schemes   http https
func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables")
	}

	app := fx.New(
		fxmodule.AllModules,
		fx.Invoke(func() {}),
	)

	if err := app.Start(context.Background()); err != nil {
		log.Fatal("failed to start:", err)
	}

	<-app.Done()

	if err := app.Stop(context.Background()); err != nil {
		log.Fatal("failed to stop:", err)
	}
}

package main

import (
	"context"
	"log"

	"github.com/joho/godotenv"
	"go.uber.org/fx"

	"subscription-service/internal/fxmodule"
)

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

package main

import (
	"context"
	"log"

	"go.uber.org/fx"

	"subscription-service/internal/fxmodule"
)

func main() {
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

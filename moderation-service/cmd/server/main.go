package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/alina965/moderation-service/internal/app"
	"github.com/alina965/moderation-service/internal/config"
)

func run() error {
	cfg, err := config.New(".env")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	application, err := app.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer application.Close()
	return application.Run(ctx)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

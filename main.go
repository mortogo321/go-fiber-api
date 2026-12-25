package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v3"

	"github.com/mortogo321/go-fiber-api/config"
	"github.com/mortogo321/go-fiber-api/database"
	"github.com/mortogo321/go-fiber-api/server"
	"github.com/mortogo321/go-fiber-api/services"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
	log.Println("server stopped")
}

// run serves until SIGINT or SIGTERM, then drains open requests and closes the connections.
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	db, err := database.ConnectPostgres(cfg)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get sql.DB: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	rdb, err := database.ConnectRedis(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	app, err := server.New(cfg, db, services.NewCacheService(rdb), os.Stdout)
	if err != nil {
		return err
	}
	return app.Listen(":"+cfg.Port, fiber.ListenConfig{GracefulContext: ctx})
}

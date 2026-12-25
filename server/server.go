// Package server assembles the HTTP application: middleware, routes and error handling.
package server

import (
	"fmt"
	"io"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"gorm.io/gorm"

	"github.com/mortogo321/go-fiber-api/config"
	"github.com/mortogo321/go-fiber-api/handlers"
	"github.com/mortogo321/go-fiber-api/middleware"
	"github.com/mortogo321/go-fiber-api/services"
	"github.com/mortogo321/go-fiber-api/utils"
)

// New builds the application and writes its request log to logOut.
func New(cfg *config.Config, db *gorm.DB, cache *services.CacheService, logOut io.Writer) (*fiber.App, error) {
	validate, err := utils.NewStructValidator()
	if err != nil {
		return nil, fmt.Errorf("create validator: %w", err)
	}

	app := fiber.New(fiber.Config{
		AppName:         "Go Fiber API",
		ErrorHandler:    utils.ErrorHandler,
		StructValidator: validate,
	})

	// The logger wraps recover and the rate limiter, so panics and refused requests are logged too.
	app.Use(requestid.New())
	app.Use(middleware.Logger(logOut))
	app.Use(recover.New(recover.Config{EnableStackTrace: true}))
	app.Use(middleware.SecurityHeaders())
	app.Use(middleware.CORS())

	// Registered before the rate limiter, so probes never use up a client's quota.
	app.Get("/api/health", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status":  "ok",
			"service": "go-fiber-api",
		})
	})

	app.Use(middleware.RateLimiter())

	requireAuth := middleware.JWTMiddleware(cfg.JWTSecret)
	authHandler := handlers.NewAuthHandler(db, cfg)
	productHandler := handlers.NewProductHandler(db, cache)

	auth := app.Group("/api/auth")
	auth.Post("/register", authHandler.Register)
	auth.Post("/login", authHandler.Login)
	auth.Get("/profile", requireAuth, authHandler.GetProfile)

	products := app.Group("/api/products", requireAuth)
	products.Get("/", productHandler.GetProducts)
	products.Get("/:id", productHandler.GetProduct)
	products.Post("/", productHandler.CreateProduct)
	products.Put("/:id", productHandler.UpdateProduct)
	products.Delete("/:id", productHandler.DeleteProduct)

	return app, nil
}

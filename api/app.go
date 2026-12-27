package main

import (
	"errors"
	"log"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/jackc/pgx/v5/pgxpool"
)

type server struct {
	db     *pgxpool.Pool
	secret []byte
	// notify is nil when no Telegram bot is set up.
	notify notifier
	events *hub
	// Notifications still being sent, waited for on shutdown.
	sending sync.WaitGroup
}

func newServer(db *pgxpool.Pool, secret []byte, notify notifier) *server {
	return &server{db: db, secret: secret, notify: notify, events: newHub()}
}

func (s *server) app() *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:      "uptime-monitor",
		ErrorHandler: errorHandler,
		// Requests come through nginx, which puts the client's address here.
		ProxyHeader:             "X-Real-IP",
		EnableTrustedProxyCheck: true,
		TrustedProxies:          []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.1"},
	})

	api := app.Group("/api")
	api.Get("/health", func(c *fiber.Ctx) error { return c.SendString("ok") })

	// Passwords tried from one address, shared by signing in and changing it.
	attempts := limiter.New(limiter.Config{
		Max:        10,
		Expiration: time.Minute,
		LimitReached: func(c *fiber.Ctx) error {
			return fiber.NewError(fiber.StatusTooManyRequests, "Terlalu banyak percobaan, tunggu sebentar")
		},
	})
	auth := api.Group("/auth", attempts)
	auth.Post("/register", s.register)
	auth.Post("/login", s.login)

	api.Get("/me", s.requireUser, s.me)
	api.Put("/me/password", attempts, s.requireUser, s.changePassword)
	api.Post("/me/telegram", s.requireUser, s.testTelegram)

	api.Get("/monitors", s.requireUser, s.listMonitors)
	api.Post("/monitors", s.requireUser, s.createMonitor)
	api.Get("/monitors/:id", s.requireUser, s.getMonitor)
	api.Put("/monitors/:id", s.requireUser, s.updateMonitor)
	api.Delete("/monitors/:id", s.requireUser, s.deleteMonitor)
	api.Post("/monitors/:id/check", s.requireUser, s.checkNow)
	api.Get("/monitors/:id/chart", s.requireUser, s.chart)
	api.Get("/monitors/:id/incidents", s.requireUser, s.listIncidents)
	api.Get("/events", s.requireUser, s.stream)

	// Open to anyone: a job reporting in, and the public status page.
	api.All("/beat/:token", s.beat)
	api.Get("/status", s.status)
	return app
}

func errorHandler(c *fiber.Ctx, err error) error {
	var e *fiber.Error
	if errors.As(err, &e) {
		return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
	}
	log.Printf("%s %s: %v", c.Method(), c.Path(), err)
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Ada masalah di server"})
}

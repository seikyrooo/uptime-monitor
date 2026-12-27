// Command api checks the monitors of uptime-monitor on their schedule and
// serves them to the web app.
package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
	// The image has no zone files; TZ picks one of these.
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

type config struct {
	databaseURL string
	jwtSecret   []byte
	port        string
	// Both or neither: the token of a Telegram bot and the chat it writes to.
	botToken, chatID string
}

func loadConfig() (config, error) {
	c := config{
		databaseURL: os.Getenv("DATABASE_URL"),
		jwtSecret:   []byte(os.Getenv("JWT_SECRET")),
		port:        os.Getenv("PORT"),
		botToken:    os.Getenv("TELEGRAM_BOT_TOKEN"),
		chatID:      os.Getenv("TELEGRAM_CHAT_ID"),
	}
	if c.port == "" {
		c.port = "8080"
	}
	if c.databaseURL == "" {
		return c, errors.New("DATABASE_URL is not set")
	}
	if len(c.jwtSecret) < 32 {
		return c, errors.New("JWT_SECRET must be at least 32 characters")
	}
	if (c.botToken == "") != (c.chatID == "") {
		return c, errors.New("set both TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID, or neither")
	}
	return c, nil
}

// openDB connects and creates the tables that are missing.
func openDB(ctx context.Context, url string) (*pgxpool.Pool, error) {
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	db, err := openDB(context.Background(), cfg.databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	var notify notifier
	if cfg.botToken != "" {
		notify = newTelegram(cfg.botToken, cfg.chatID)
	}
	s := newServer(db, cfg.jwtSecret, notify)
	app := s.app()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	worker := make(chan struct{})
	go func() {
		s.run(ctx)
		close(worker)
	}()
	go func() {
		<-ctx.Done()
		s.events.close()
		_ = app.ShutdownWithTimeout(5 * time.Second)
	}()
	if err := app.Listen(":" + cfg.port); err != nil {
		log.Fatal(err)
	}
	<-worker
	s.sending.Wait()
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
)

type notifier interface {
	send(ctx context.Context, text string) error
}

// telegram sends messages from a bot to one chat
// (https://core.telegram.org/bots/api#sendmessage).
type telegram struct {
	token, chat string
	// Where the Bot API is. Tests point it elsewhere.
	api  string
	http *http.Client
}

func newTelegram(token, chat string) *telegram {
	return &telegram{token: token, chat: chat, api: "https://api.telegram.org", http: &http.Client{Timeout: 10 * time.Second}}
}

func (t *telegram) send(ctx context.Context, text string) error {
	body, err := json.Marshal(map[string]any{"chat_id": t.chat, "text": text, "disable_web_page_preview": true})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.api+"/bot"+t.token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := t.http.Do(req)
	if err != nil {
		// The error holds the address, and with it the bot token.
		return fmt.Errorf("sendMessage: could not connect")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		var out struct {
			Description string `json:"description"`
		}
		_ = json.NewDecoder(res.Body).Decode(&out)
		return fmt.Errorf("sendMessage: %s %s", res.Status, out.Description)
	}
	return nil
}

// testTelegram sends a message right away, so the setup can be tried.
func (s *server) testTelegram(c *fiber.Ctx) error {
	if s.notify == nil {
		return fiber.NewError(fiber.StatusNotFound, "Telegram belum diatur di server")
	}
	if err := s.notify.send(c.Context(), "Pesan uji dari uptime-monitor. Notifikasi sudah tersambung."); err != nil {
		log.Printf("telegram: %v", err)
		return fiber.NewError(fiber.StatusBadGateway, "Pesan tidak terkirim. Periksa token bot dan chat id-nya.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

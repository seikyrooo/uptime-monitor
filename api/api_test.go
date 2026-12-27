package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// fakeNotify keeps the messages it was asked to send.
type fakeNotify struct {
	mu   sync.Mutex
	sent []string
}

func (f *fakeNotify) send(_ context.Context, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, text)
	return nil
}

func (f *fakeNotify) messages(s *server) []string {
	s.sending.Wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent...)
}

// The tests empty the tables of TEST_DATABASE_URL, so it must not point at real data.
func testServer(t *testing.T, notify notifier) (*fiber.App, *server, *pgxpool.Pool) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := openDB(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.Exec(context.Background(), `TRUNCATE users CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := newServer(db, []byte(strings.Repeat("s", 32)), notify)
	return s.app(), s, db
}

func testApp(t *testing.T) (*fiber.App, *pgxpool.Pool) {
	app, _, db := testServer(t, nil)
	return app, db
}

func call(t *testing.T, app *fiber.App, method, path, token, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(out)
}

func signUp(t *testing.T, app *fiber.App, email string) string {
	t.Helper()
	code, body := call(t, app, "POST", "/api/auth/register", "", `{"email":"`+email+`","password":"rahasia123"}`)
	if code != http.StatusCreated {
		t.Fatalf("register %s: %d %s", email, code, body)
	}
	var out struct{ Token string }
	_ = json.Unmarshal([]byte(body), &out)
	return out.Token
}

// addUser creates an account the way signing up cannot once one exists, to
// check that accounts never see each other's monitors.
func addUser(t *testing.T, app *fiber.App, db *pgxpool.Pool, email string) string {
	t.Helper()
	hash, _ := bcrypt.GenerateFromPassword([]byte("rahasia123"), bcrypt.MinCost)
	if _, err := db.Exec(context.Background(),
		`INSERT INTO users (email, password_hash) VALUES ($1, $2)`, email, string(hash)); err != nil {
		t.Fatal(err)
	}
	code, body := call(t, app, "POST", "/api/auth/login", "", `{"email":"`+email+`","password":"rahasia123"}`)
	if code != http.StatusOK {
		t.Fatalf("login %s: %d %s", email, code, body)
	}
	var out struct{ Token string }
	_ = json.Unmarshal([]byte(body), &out)
	return out.Token
}

func addMonitor(t *testing.T, app *fiber.App, token, body string) summary {
	t.Helper()
	code, out := call(t, app, "POST", "/api/monitors", token, body)
	if code != http.StatusCreated {
		t.Fatalf("add %s: %d %s", body, code, out)
	}
	var m summary
	_ = json.Unmarshal([]byte(out), &m)
	return m
}

func getMonitor(t *testing.T, app *fiber.App, token string, id int64) summary {
	t.Helper()
	code, out := call(t, app, "GET", "/api/monitors/"+strconv.FormatInt(id, 10), token, "")
	if code != http.StatusOK {
		t.Fatalf("get %d: %d %s", id, code, out)
	}
	var m summary
	_ = json.Unmarshal([]byte(out), &m)
	return m
}

func TestOneAccount(t *testing.T) {
	app, _ := testApp(t)
	token := signUp(t, app, "Dwiko@Example.com ")
	if code, body := call(t, app, "GET", "/api/me", token, ""); code != 200 ||
		!strings.Contains(body, `"dwiko@example.com"`) || !strings.Contains(body, `"telegram":false`) {
		t.Errorf("me: %d %s", code, body)
	}
	if code, _ := call(t, app, "POST", "/api/auth/register", "", `{"email":"lain@example.com","password":"rahasia123"}`); code != http.StatusForbidden {
		t.Errorf("a second account: %d", code)
	}
	for _, wrong := range []string{
		`{"email":"dwiko@example.com","password":"salah12345"}`,
		`{"email":"siapa@example.com","password":"rahasia123"}`,
	} {
		if code, _ := call(t, app, "POST", "/api/auth/login", "", wrong); code != http.StatusUnauthorized {
			t.Errorf("%s: %d", wrong, code)
		}
	}
	for _, token := range []string{"", "bukan-token"} {
		if code, _ := call(t, app, "GET", "/api/monitors", token, ""); code != http.StatusUnauthorized {
			t.Errorf("monitors with token %q: %d", token, code)
		}
	}
}

func TestPassword(t *testing.T) {
	app, _ := testApp(t)
	old := signUp(t, app, "a@example.com")
	change := func(token, current, password string) (int, string) {
		return call(t, app, "PUT", "/api/me/password", token,
			`{"current":"`+current+`","password":"`+password+`"}`)
	}
	if code, _ := change(old, "salah12345", "baru123456"); code != http.StatusBadRequest {
		t.Errorf("wrong current password: %d", code)
	}
	code, body := change(old, "rahasia123", "baru123456")
	if code != http.StatusOK {
		t.Fatalf("change: %d %s", code, body)
	}
	var out struct{ Token string }
	_ = json.Unmarshal([]byte(body), &out)
	if code, _ := call(t, app, "GET", "/api/me", old, ""); code != http.StatusUnauthorized {
		t.Errorf("token from before the change: %d", code)
	}
	if code, _ := call(t, app, "GET", "/api/me", out.Token, ""); code != http.StatusOK {
		t.Errorf("token from the change: %d", code)
	}
}

func TestMonitors(t *testing.T) {
	app, db := testApp(t)
	dwiko := signUp(t, app, "dwiko@example.com")

	for _, bad := range []struct{ body, want string }{
		{`{"name":"","kind":"http","target":"https://a.example","interval":60}`, "Nama"},
		{`{"name":"A","kind":"ping","target":"a.example","interval":60}`, "Jenisnya"},
		{`{"name":"A","kind":"http","target":"a.example","interval":60}`, "http://"},
		{`{"name":"A","kind":"http","target":"ftp://a.example","interval":60}`, "http://"},
		{`{"name":"A","kind":"tcp","target":"a.example","interval":60}`, "host dan port"},
		{`{"name":"A","kind":"tcp","target":"a.example:99999","interval":60}`, "host dan port"},
		{`{"name":"A","kind":"http","target":"https://a.example","interval":10}`, "Interval"},
		{`{"name":"A","kind":"http","target":"https://a.example","interval":20,"timeout":20}`, "lebih pendek"},
		{`{"name":"A","kind":"http","target":"https://a.example","interval":60,"expect":42}`, "Kode status"},
		{`{"name":"A","kind":"http","target":"https://a.example","interval":60,"failures":11}`, "gagal"},
		{`{"name":"A","kind":"heartbeat","interval":30}`, "Batas tunggu"},
	} {
		if code, body := call(t, app, "POST", "/api/monitors", dwiko, bad.body); code != 400 || !strings.Contains(body, bad.want) {
			t.Errorf("%s: %d %s", bad.body, code, body)
		}
	}

	web := addMonitor(t, app, dwiko, `{"name":" Situs ","kind":"http","target":"https://a.example","interval":60}`)
	if web.Name != "Situs" || web.Timeout != 10 || web.Failures != 2 || web.State != "pending" || web.Token != nil ||
		web.Uptime["24h"] != nil || len(web.Recent) != 0 {
		t.Errorf("added: %+v", web)
	}
	beat := addMonitor(t, app, dwiko, `{"name":"Backup","kind":"heartbeat","target":"diabaikan","interval":3600}`)
	if beat.Token == nil || len(*beat.Token) != 32 || beat.Target != "" || beat.Failures != 1 {
		t.Errorf("heartbeat: %+v", beat)
	}

	other := addUser(t, app, db, "lain@example.com")
	if code, body := call(t, app, "GET", "/api/monitors", other, ""); code != 200 || body != "[]" {
		t.Errorf("another account's list: %d %s", code, body)
	}
	path := "/api/monitors/" + strconv.FormatInt(web.ID, 10)
	for _, method := range []string{"GET", "DELETE"} {
		if code, _ := call(t, app, method, path, other, ""); code != 404 {
			t.Errorf("%s by another account: %d", method, code)
		}
	}

	// A new target starts over: what was found about the old one is gone.
	ctx := context.Background()
	if _, err := db.Exec(ctx, `UPDATE monitors SET state = 'down', fail_count = 3 WHERE id = $1`, web.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO incidents (monitor_id, started) VALUES ($1, now())`, web.ID); err != nil {
		t.Fatal(err)
	}
	code, body := call(t, app, "PUT", path, dwiko, `{"name":"Situs","kind":"http","target":"https://b.example","interval":60}`)
	var after summary
	_ = json.Unmarshal([]byte(body), &after)
	var open int
	_ = db.QueryRow(ctx, `SELECT count(*) FROM incidents WHERE monitor_id = $1 AND ended IS NULL`, web.ID).Scan(&open)
	if code != 200 || after.State != "pending" || after.Target != "https://b.example" || open != 0 {
		t.Errorf("new target: %d %s, %d open incidents", code, body, open)
	}
	// Only the name changes: the state stays.
	_, _ = db.Exec(ctx, `UPDATE monitors SET state = 'up' WHERE id = $1`, web.ID)
	call(t, app, "PUT", path, dwiko, `{"name":"Situs utama","kind":"http","target":"https://b.example","interval":60}`)
	if m := getMonitor(t, app, dwiko, web.ID); m.State != "up" || m.Name != "Situs utama" {
		t.Errorf("renamed: %+v", m)
	}

	if code, _ := call(t, app, "DELETE", path, dwiko, ""); code != http.StatusNoContent {
		t.Errorf("delete: %d", code)
	}
	if code, _ := call(t, app, "GET", path, dwiko, ""); code != 404 {
		t.Errorf("after delete: %d", code)
	}
}

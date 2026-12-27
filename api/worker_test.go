package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = io.WriteString(w, "semua baik")
		case "/moved":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/slow":
			time.Sleep(1500 * time.Millisecond)
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer tlsSrv.Close()
	listener, _ := net.Listen("tcp", "127.0.0.1:0")
	defer listener.Close()
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedAddr := closed.Addr().String()
	closed.Close()

	status := func(n int) *int { return &n }
	for _, c := range []struct {
		m    monitor
		ok   bool
		want string
	}{
		{monitor{Kind: "http", Target: srv.URL + "/ok"}, true, "HTTP 200"},
		{monitor{Kind: "http", Target: srv.URL + "/moved"}, true, "HTTP 200"},
		{monitor{Kind: "http", Target: srv.URL + "/ok", Keyword: "baik"}, true, "HTTP 200"},
		{monitor{Kind: "http", Target: srv.URL + "/ok", Keyword: "rusak"}, false, `kata "rusak" tidak ada`},
		{monitor{Kind: "http", Target: srv.URL + "/ok", Expect: status(201)}, false, "HTTP 200, harusnya 201"},
		{monitor{Kind: "http", Target: srv.URL + "/down"}, false, "HTTP 503"},
		{monitor{Kind: "http", Target: srv.URL + "/down", Expect: status(503)}, true, "HTTP 503"},
		{monitor{Kind: "http", Target: srv.URL + "/slow", Timeout: 1}, false, "Tidak ada jawaban dalam 1 detik"},
		{monitor{Kind: "http", Target: tlsSrv.URL}, false, "Sertifikat TLS tidak valid"},
		{monitor{Kind: "http", Target: "http://" + closedAddr}, false, "Koneksi ditolak"},
		{monitor{Kind: "tcp", Target: listener.Addr().String()}, true, "Port terbuka"},
		{monitor{Kind: "tcp", Target: closedAddr}, false, "Koneksi ditolak"},
	} {
		if c.m.Timeout == 0 {
			c.m.Timeout = 5
		}
		got := probe(context.Background(), &c.m)
		if got.OK != c.ok || !strings.Contains(got.Message, c.want) {
			t.Errorf("%s %s: %+v, want ok=%v %q", c.m.Kind, c.m.Target, got, c.ok, c.want)
		}
		if got.OK && got.MS == nil {
			t.Errorf("%s: no response time", c.m.Target)
		}
	}
}

func TestRecord(t *testing.T) {
	notify := &fakeNotify{}
	app, s, _ := testServer(t, notify)
	dwiko := signUp(t, app, "dwiko@example.com")
	m := addMonitor(t, app, dwiko, `{"name":"Situs","kind":"http","target":"https://a.example","interval":60,"failures":2}`)
	ctx := context.Background()
	ms := 120
	step := func(res result) summary {
		t.Helper()
		if err := s.record(ctx, m.ID, res); err != nil {
			t.Fatal(err)
		}
		return getMonitor(t, app, dwiko, m.ID)
	}

	if got := step(result{OK: true, MS: &ms, Message: "HTTP 200"}); got.State != "up" || got.Uptime["24h"] == nil || *got.Uptime["24h"] != 1 {
		t.Errorf("first good check: %+v", got)
	}
	first := step(failed("HTTP 502"))
	if first.State != "up" || len(notify.messages(s)) != 0 {
		t.Errorf("one failure is not down yet: %s, %q", first.State, notify.messages(s))
	}
	down := step(failed("HTTP 502"))
	if down.State != "down" || down.Message != "HTTP 502" || down.Since.After(*first.Checked) {
		t.Errorf("second failure: %+v", down)
	}
	step(failed("Koneksi ditolak"))
	if sent := notify.messages(s); len(sent) != 1 || !strings.HasPrefix(sent[0], "Mati: Situs (https://a.example)\nHTTP 502, sejak ") {
		t.Errorf("down message: %q", sent)
	}
	back := step(result{OK: true, MS: &ms, Message: "HTTP 200"})
	if back.State != "up" || *back.Uptime["24h"] >= 1 || len(back.Recent) != 5 || *back.Avg != 120 {
		t.Errorf("back up: %+v", back)
	}
	if sent := notify.messages(s); len(sent) != 2 || sent[1] != "Hidup lagi: Situs (https://a.example)\nMati selama kurang dari 1 menit." {
		t.Errorf("up message: %q", sent)
	}
	code, body := call(t, app, "GET", "/api/monitors/"+strconv.FormatInt(m.ID, 10)+"/incidents", dwiko, "")
	var incidents []struct {
		Ended  *time.Time
		Reason string
	}
	_ = json.Unmarshal([]byte(body), &incidents)
	if code != 200 || len(incidents) != 1 || incidents[0].Ended == nil || incidents[0].Reason != "HTTP 502" {
		t.Errorf("incidents: %d %s", code, body)
	}
	code, body = call(t, app, "GET", "/api/monitors/"+strconv.FormatInt(m.ID, 10)+"/chart?range=24h", dwiko, "")
	if code != 200 || !strings.Contains(body, `"checks":5,"failed":3`) {
		t.Errorf("chart: %d %s", code, body)
	}
}

func TestRunDue(t *testing.T) {
	app, s, db := testServer(t, nil)
	dwiko := signUp(t, app, "dwiko@example.com")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := closed.Addr().String()
	closed.Close()

	up := addMonitor(t, app, dwiko, `{"name":"Web","kind":"http","target":"`+srv.URL+`","interval":60}`)
	down := addMonitor(t, app, dwiko, `{"name":"DB","kind":"tcp","target":"`+addr+`","interval":60,"failures":1}`)
	paused := addMonitor(t, app, dwiko, `{"name":"Lama","kind":"http","target":"`+srv.URL+`","interval":60,"paused":true}`)

	ctx := context.Background()
	s.runDue(ctx)
	s.runDue(ctx) // nothing is due again so soon
	if m := getMonitor(t, app, dwiko, up.ID); m.State != "up" || len(m.Recent) != 1 || m.MS == nil {
		t.Errorf("web: %+v", m)
	}
	if m := getMonitor(t, app, dwiko, down.ID); m.State != "down" || m.Message != "Koneksi ditolak" || len(m.Recent) != 1 {
		t.Errorf("db: %+v", m)
	}
	if m := getMonitor(t, app, dwiko, paused.ID); m.State != "pending" || len(m.Recent) != 0 {
		t.Errorf("paused: %+v", m)
	}
	if code, _ := call(t, app, "POST", "/api/monitors/"+strconv.FormatInt(paused.ID, 10)+"/check", dwiko, ""); code != 400 {
		t.Errorf("checking a paused monitor: %d", code)
	}

	// Checking by hand does not wait for the turn.
	code, body := call(t, app, "POST", "/api/monitors/"+strconv.FormatInt(up.ID, 10)+"/check", dwiko, "")
	if code != 200 || !strings.Contains(body, `"state":"up"`) {
		t.Errorf("check now: %d %s", code, body)
	}
	var count int
	_ = db.QueryRow(ctx, `SELECT count(*) FROM checks WHERE monitor_id = $1`, up.ID).Scan(&count)
	if count != 2 {
		t.Errorf("checks after checking by hand: %d", count)
	}
}

func TestHeartbeat(t *testing.T) {
	notify := &fakeNotify{}
	app, s, db := testServer(t, notify)
	dwiko := signUp(t, app, "dwiko@example.com")
	m := addMonitor(t, app, dwiko, `{"name":"Backup","kind":"heartbeat","interval":60}`)
	ctx := context.Background()

	s.runDue(ctx) // just made: not late yet
	if got := getMonitor(t, app, dwiko, m.ID); got.State != "pending" {
		t.Errorf("before any signal: %+v", got)
	}
	if code, body := call(t, app, "GET", "/api/beat/"+*m.Token, "", ""); code != 200 || body != "ok\n" {
		t.Errorf("beat: %d %q", code, body)
	}
	if code, _ := call(t, app, "POST", "/api/beat/bukan-token", "", ""); code != 404 {
		t.Errorf("unknown beat: %d", code)
	}
	if got := getMonitor(t, app, dwiko, m.ID); got.State != "up" || got.Beat == nil || got.Message != "Sinyal diterima" {
		t.Errorf("after a signal: %+v", got)
	}
	if code, _ := call(t, app, "POST", "/api/monitors/"+strconv.FormatInt(m.ID, 10)+"/check", dwiko, ""); code != 400 {
		t.Errorf("checking a heartbeat by hand: %d", code)
	}

	// The job stops reporting in.
	if _, err := db.Exec(ctx, `UPDATE monitors SET last_beat = now() - interval '2 minutes', claimed_at = NULL WHERE id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	s.runDue(ctx)
	if got := getMonitor(t, app, dwiko, m.ID); got.State != "down" || !strings.HasPrefix(got.Message, "Tidak ada sinyal sejak ") {
		t.Errorf("late: %+v", got)
	}
	// Still late a moment later: not noted again until another wait passes.
	_, _ = db.Exec(ctx, `UPDATE monitors SET claimed_at = NULL WHERE id = $1`, m.ID)
	s.runDue(ctx)
	if got := getMonitor(t, app, dwiko, m.ID); len(got.Recent) != 2 {
		t.Errorf("checks while down: %d", len(got.Recent))
	}
	call(t, app, "HEAD", "/api/beat/"+*m.Token, "", "")
	sent := notify.messages(s)
	if len(sent) != 2 || !strings.HasPrefix(sent[0], "Mati: Backup\n") || !strings.HasPrefix(sent[1], "Hidup lagi: Backup\n") {
		t.Errorf("messages: %q", sent)
	}

	// Paused, a signal is answered but not kept.
	path := "/api/monitors/" + strconv.FormatInt(m.ID, 10)
	call(t, app, "PUT", path, dwiko, `{"name":"Backup","kind":"heartbeat","interval":60,"paused":true}`)
	if code, _ := call(t, app, "POST", "/api/beat/"+*m.Token, "", ""); code != 200 {
		t.Errorf("beat while paused: %d", code)
	}
	if got := getMonitor(t, app, dwiko, m.ID); got.State != "pending" || got.Beat != nil {
		t.Errorf("after a beat while paused: %+v", got)
	}
}

func TestStatus(t *testing.T) {
	app, s, _ := testServer(t, nil)
	dwiko := signUp(t, app, "dwiko@example.com")
	shown := addMonitor(t, app, dwiko, `{"name":"Web","kind":"http","target":"https://rahasia.example","interval":60,"public":true}`)
	addMonitor(t, app, dwiko, `{"name":"Internal","kind":"tcp","target":"10.0.0.5:5432","interval":60}`)
	ms := 50
	if err := s.record(context.Background(), shown.ID, result{OK: true, MS: &ms, Message: "HTTP 200"}); err != nil {
		t.Fatal(err)
	}
	code, body := call(t, app, "GET", "/api/status", "", "")
	var out struct {
		Monitors []struct {
			Name   string
			State  string
			Uptime *float64
			Days   []day
		}
	}
	_ = json.Unmarshal([]byte(body), &out)
	if code != 200 || len(out.Monitors) != 1 || out.Monitors[0].Name != "Web" || out.Monitors[0].State != "up" ||
		len(out.Monitors[0].Days) != 30 || out.Monitors[0].Days[29].Uptime == nil || out.Monitors[0].Days[0].Uptime != nil {
		t.Errorf("status: %d %s", code, body)
	}
	if strings.Contains(body, "rahasia") || strings.Contains(body, "Internal") {
		t.Errorf("status shows what it should not: %s", body)
	}
}

func TestUptime(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	long := now.AddDate(-1, 0, 0)
	hour := []span{{from: now.Add(-3 * time.Hour), to: now.Add(-2 * time.Hour)}}
	if u := uptime(long, now, 24*time.Hour, hour); *u != 23.0/24 {
		t.Errorf("an hour down in a day: %v", *u)
	}
	if u := uptime(long, now, 24*time.Hour, []span{{from: now.Add(-6 * time.Hour)}}); *u != 0.75 {
		t.Errorf("down for the last 6 hours: %v", *u)
	}
	if u := uptime(now.Add(-2*time.Hour), now, 24*time.Hour, []span{{from: now.Add(-90 * time.Minute), to: now.Add(-30 * time.Minute)}}); *u != 0.5 {
		t.Errorf("made 2 hours ago: %v", *u)
	}
	if u := uptime(long, now, 24*time.Hour, []span{{from: now.AddDate(0, 0, -3), to: now.AddDate(0, 0, -2)}}); *u != 1 {
		t.Errorf("down before the window: %v", *u)
	}
	if u := uptime(now, now, time.Hour, nil); u != nil {
		t.Errorf("made just now: %v", *u)
	}

	days := daily(now.Add(-36*time.Hour), now, 3, hour, time.UTC)
	if len(days) != 3 || days[0].Uptime != nil || days[0].Day != "2026-12-25" || *days[1].Uptime != 1 || *days[2].Uptime != 11.0/12 {
		t.Errorf("daily: %+v", days)
	}
}

func TestHub(t *testing.T) {
	h := newHub()
	a := h.subscribe(1)
	b := h.subscribe(2)
	h.publish(1)
	h.publish(1)
	if len(a) != 1 || len(b) != 0 {
		t.Errorf("after two changes: %d and %d waiting", len(a), len(b))
	}
	h.unsubscribe(1, a)
	h.unsubscribe(2, b)
	if len(h.subs) != 0 {
		t.Errorf("left subscribed: %v", h.subs)
	}
}

func TestTelegram(t *testing.T) {
	var got map[string]any
	var path string
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		if fail {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"ok":false,"description":"Unauthorized"}`)
		}
	}))
	defer srv.Close()
	bot := newTelegram("123:abc", "42")
	bot.api = srv.URL
	app, _, _ := testServer(t, bot)
	dwiko := signUp(t, app, "dwiko@example.com")

	if code, _ := call(t, app, "POST", "/api/me/telegram", dwiko, ""); code != http.StatusNoContent ||
		path != "/bot123:abc/sendMessage" || got["chat_id"] != "42" || !strings.HasPrefix(got["text"].(string), "Pesan uji") {
		t.Errorf("test message: %d %s %v", code, path, got)
	}
	fail = true
	if code, body := call(t, app, "POST", "/api/me/telegram", dwiko, ""); code != http.StatusBadGateway || strings.Contains(body, "123:abc") {
		t.Errorf("refused: %d %s", code, body)
	}

	off, _ := testApp(t)
	token := signUp(t, off, "dwiko@example.com")
	if code, _ := call(t, off, "POST", "/api/me/telegram", token, ""); code != 404 {
		t.Errorf("without a bot: %d", code)
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second:           "kurang dari 1 menit",
		4 * time.Minute:            "4 menit",
		72 * time.Minute:           "1 jam 12 menit",
		2 * time.Hour:              "2 jam",
		51 * time.Hour:             "2 hari 3 jam",
		48*time.Hour + time.Minute: "2 hari",
	} {
		if got := duration(d); got != want {
			t.Errorf("duration(%v) = %q, want %q", d, got, want)
		}
	}
}

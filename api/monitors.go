package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
)

type monitor struct {
	ID       int64      `json:"id"`
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	Target   string     `json:"target"`
	Interval int        `json:"interval"`
	Timeout  int        `json:"timeout"`
	Expect   *int       `json:"expect"`
	Keyword  string     `json:"keyword"`
	Failures int        `json:"failures"`
	Paused   bool       `json:"paused"`
	Public   bool       `json:"public"`
	Token    *string    `json:"token"`
	State    string     `json:"state"`
	Since    time.Time  `json:"since"`
	Checked  *time.Time `json:"checked"`
	MS       *int       `json:"ms"`
	Message  string     `json:"message"`
	Beat     *time.Time `json:"beat"`
	Created  time.Time  `json:"created"`
}

const monitorColumns = `id, name, kind, target, interval_s, timeout_s, expect, keyword, failures,
	paused, public, token, state, state_since, checked_at, last_ms, message, last_beat, created_at`

const maxMonitors = 200

var errNoMonitor = fiber.NewError(fiber.StatusNotFound, "Layanan tidak ditemukan")

// clean fills in the defaults, tidies the input and returns what is wrong
// with it, if anything.
func (m *monitor) clean() string {
	m.Name = strings.TrimSpace(m.Name)
	m.Target = strings.TrimSpace(m.Target)
	m.Keyword = strings.TrimSpace(m.Keyword)
	if m.Timeout == 0 {
		m.Timeout = 10
	}
	if m.Failures == 0 {
		m.Failures = 2
		if m.Kind == "heartbeat" {
			m.Failures = 1
		}
	}
	if m.Name == "" || utf8.RuneCountInString(m.Name) > 60 {
		return "Nama harus diisi, paling banyak 60 karakter"
	}
	switch m.Kind {
	case "http":
		u, err := url.Parse(m.Target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(m.Target) > 2000 {
			return "Alamat harus lengkap, diawali http:// atau https://"
		}
	case "tcp":
		host, port, err := net.SplitHostPort(m.Target)
		n, _ := strconv.Atoi(port)
		if err != nil || host == "" || n < 1 || n > 65535 || len(m.Target) > 300 {
			return "Tulis host dan port, misalnya db.example.com:5432"
		}
		m.Expect, m.Keyword = nil, ""
	case "heartbeat":
		m.Target, m.Expect, m.Keyword = "", nil, ""
		if m.Interval < 60 || m.Interval > 7*86400 {
			return "Batas tunggu 1 menit sampai 7 hari"
		}
	default:
		return "Jenisnya harus HTTP, TCP, atau heartbeat"
	}
	switch {
	case m.Kind != "heartbeat" && (m.Interval < 20 || m.Interval > 86400):
		return "Interval 20 detik sampai 1 hari"
	case m.Timeout < 1 || m.Timeout > 30:
		return "Batas waktu 1 sampai 30 detik"
	case m.Kind != "heartbeat" && m.Timeout >= m.Interval:
		return "Batas waktu harus lebih pendek dari interval"
	case m.Expect != nil && (*m.Expect < 100 || *m.Expect > 599):
		return "Kode status 100 sampai 599"
	case utf8.RuneCountInString(m.Keyword) > 200:
		return "Kata kunci paling banyak 200 karakter"
	case m.Failures < 1 || m.Failures > 10:
		return "Jumlah gagal 1 sampai 10"
	}
	return ""
}

func readMonitor(c *fiber.Ctx) (monitor, error) {
	var m monitor
	if err := c.BodyParser(&m); err != nil {
		return m, fiber.NewError(fiber.StatusBadRequest, "Data layanan tidak terbaca")
	}
	if msg := m.clean(); msg != "" {
		return m, fiber.NewError(fiber.StatusBadRequest, msg)
	}
	return m, nil
}

func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *server) createMonitor(c *fiber.Ctx) error {
	m, err := readMonitor(c)
	if err != nil {
		return err
	}
	if m.Kind == "heartbeat" {
		t, err := newToken()
		if err != nil {
			return err
		}
		m.Token = &t
	}
	var id int64
	err = s.db.QueryRow(c.Context(),
		`INSERT INTO monitors (user_id, name, kind, target, interval_s, timeout_s, expect, keyword, failures, paused, public, token)
		 SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
		 WHERE (SELECT count(*) FROM monitors WHERE user_id = $1) < $13
		 RETURNING id`,
		c.Locals("user"), m.Name, m.Kind, m.Target, m.Interval, m.Timeout, m.Expect, m.Keyword, m.Failures,
		m.Paused, m.Public, m.Token, maxMonitors).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusBadRequest, "Paling banyak 200 layanan")
	}
	if err != nil {
		return err
	}
	s.events.publish(c.Locals("user").(int64))
	return s.sendSummary(c.Status(fiber.StatusCreated), id)
}

// updateMonitor saves the settings and has the monitor checked again soon.
// What it found before no longer says anything once it watches something
// else or is paused, so it then starts over as pending.
func (s *server) updateMonitor(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return errNoMonitor
	}
	m, err := readMonitor(c)
	if err != nil {
		return err
	}
	user := c.Locals("user").(int64)
	err = pgx.BeginFunc(c.Context(), s.db, func(tx pgx.Tx) error {
		var kind, target string
		var paused bool
		var token *string
		err := tx.QueryRow(c.Context(),
			`SELECT kind, target, paused, token FROM monitors WHERE id = $1 AND user_id = $2 FOR UPDATE`,
			id, user).Scan(&kind, &target, &paused, &token)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoMonitor
		}
		if err != nil {
			return err
		}
		reset := kind != m.Kind || target != m.Target || paused != m.Paused
		if m.Kind == "heartbeat" && token == nil {
			t, err := newToken()
			if err != nil {
				return err
			}
			token = &t
		}
		if m.Kind != "heartbeat" {
			token = nil
		}
		if _, err := tx.Exec(c.Context(),
			`UPDATE monitors SET name = $2, kind = $3, target = $4, interval_s = $5, timeout_s = $6, expect = $7,
			   keyword = $8, failures = $9, paused = $10, public = $11, token = $12, claimed_at = NULL
			 WHERE id = $1`,
			id, m.Name, m.Kind, m.Target, m.Interval, m.Timeout, m.Expect, m.Keyword, m.Failures,
			m.Paused, m.Public, token); err != nil {
			return err
		}
		if !reset {
			return nil
		}
		if _, err := tx.Exec(c.Context(),
			`UPDATE monitors SET state = 'pending', state_since = now(), fail_count = 0, fail_since = NULL,
			   last_ms = NULL, message = '', last_beat = NULL
			 WHERE id = $1`, id); err != nil {
			return err
		}
		_, err = tx.Exec(c.Context(), `UPDATE incidents SET ended = now() WHERE monitor_id = $1 AND ended IS NULL`, id)
		return err
	})
	if err != nil {
		return err
	}
	s.events.publish(user)
	return s.sendSummary(c, int64(id))
}

func (s *server) deleteMonitor(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return errNoMonitor
	}
	tag, err := s.db.Exec(c.Context(), `DELETE FROM monitors WHERE id = $1 AND user_id = $2`, id, c.Locals("user"))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNoMonitor
	}
	s.events.publish(c.Locals("user").(int64))
	return c.SendStatus(fiber.StatusNoContent)
}

// owned is the monitor of the signed-in account with the id in the path.
func (s *server) owned(c *fiber.Ctx) (*monitor, error) {
	id, err := c.ParamsInt("id")
	if err != nil {
		return nil, errNoMonitor
	}
	rows, err := s.db.Query(c.Context(),
		`SELECT `+monitorColumns+` FROM monitors WHERE id = $1 AND user_id = $2`, id, c.Locals("user"))
	if err != nil {
		return nil, err
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[monitor])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoMonitor
	}
	return m, err
}

// checkNow checks a monitor right away instead of waiting for its turn.
func (s *server) checkNow(c *fiber.Ctx) error {
	m, err := s.owned(c)
	if err != nil {
		return err
	}
	if m.Kind == "heartbeat" {
		return fiber.NewError(fiber.StatusBadRequest, "Heartbeat menunggu sinyal, tidak dicek dari sini")
	}
	if m.Paused {
		return fiber.NewError(fiber.StatusBadRequest, "Lanjutkan pemantauan dulu untuk mengecek")
	}
	if err := s.record(c.Context(), m.ID, probe(c.Context(), m)); err != nil {
		return err
	}
	return s.sendSummary(c, m.ID)
}

type tick struct {
	OK bool      `json:"ok"`
	MS *int      `json:"ms"`
	At time.Time `json:"at"`
}

// summary is a monitor with what the dashboard shows about it.
type summary struct {
	monitor
	// Uptime over the last 24 hours, 7 days and 30 days, from 0 to 1, or
	// null before the first check.
	Uptime map[string]*float64 `json:"uptime"`
	// Average response time over the last 24 hours.
	Avg *int `json:"avg"`
	// The last checks, oldest first.
	Recent []tick `json:"recent"`
}

const recentChecks = 40

// summaries reads the monitors of an account, or the one with id when it is
// not zero.
func (s *server) summaries(c *fiber.Ctx, user, id int64) ([]summary, error) {
	rows, err := s.db.Query(c.Context(),
		`SELECT `+monitorColumns+` FROM monitors WHERE user_id = $1 AND ($2 = 0 OR id = $2) ORDER BY lower(name), id`,
		user, id)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[monitor])
	if err != nil {
		return nil, err
	}
	out := make([]summary, len(list))
	ids := make([]int64, len(list))
	at := map[int64]*summary{}
	for i, m := range list {
		out[i] = summary{monitor: m, Uptime: map[string]*float64{}, Recent: []tick{}}
		ids[i] = m.ID
		at[m.ID] = &out[i]
	}
	if len(list) == 0 {
		return out, nil
	}

	down, err := s.downtime(c, ids, 30*24*time.Hour)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range out {
		m := &out[i]
		if m.Checked == nil {
			continue
		}
		for name, window := range map[string]time.Duration{"24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour} {
			m.Uptime[name] = uptime(m.Created, now, window, down[m.ID])
		}
	}

	rows, err = s.db.Query(c.Context(),
		`SELECT m.id, c.ok, c.ms, c.at FROM unnest($1::bigint[]) AS m (id)
		 CROSS JOIN LATERAL (SELECT ok, ms, at FROM checks WHERE monitor_id = m.id ORDER BY at DESC LIMIT $2) c
		 ORDER BY m.id, c.at`, ids, recentChecks)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var t tick
		if err := rows.Scan(&id, &t.OK, &t.MS, &t.At); err != nil {
			return nil, err
		}
		at[id].Recent = append(at[id].Recent, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.Query(c.Context(),
		`SELECT monitor_id, round(avg(ms))::int FROM checks
		 WHERE monitor_id = ANY($1) AND ok AND ms IS NOT NULL AND at > now() - interval '24 hours'
		 GROUP BY monitor_id`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var avg int
		if err := rows.Scan(&id, &avg); err != nil {
			return nil, err
		}
		at[id].Avg = &avg
	}
	return out, rows.Err()
}

// downtime reads the incidents of the monitors that reach into the last
// window.
func (s *server) downtime(c *fiber.Ctx, ids []int64, window time.Duration) (map[int64][]span, error) {
	rows, err := s.db.Query(c.Context(),
		`SELECT monitor_id, started, ended FROM incidents
		 WHERE monitor_id = ANY($1) AND coalesce(ended, now()) > now() - make_interval(secs => $2)`,
		ids, window.Seconds())
	if err != nil {
		return nil, err
	}
	down := map[int64][]span{}
	for rows.Next() {
		var id int64
		var sp span
		var ended *time.Time
		if err := rows.Scan(&id, &sp.from, &ended); err != nil {
			return nil, err
		}
		if ended != nil {
			sp.to = *ended
		}
		down[id] = append(down[id], sp)
	}
	return down, rows.Err()
}

func (s *server) listMonitors(c *fiber.Ctx) error {
	list, err := s.summaries(c, c.Locals("user").(int64), 0)
	if err != nil {
		return err
	}
	return c.JSON(list)
}

func (s *server) getMonitor(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return errNoMonitor
	}
	return s.sendSummary(c, int64(id))
}

func (s *server) sendSummary(c *fiber.Ctx, id int64) error {
	if id == 0 {
		return errNoMonitor
	}
	list, err := s.summaries(c, c.Locals("user").(int64), id)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return errNoMonitor
	}
	return c.JSON(list[0])
}

// chart has the response times of a monitor over a range, averaged into
// buckets so that a month fits on a screen.
func (s *server) chart(c *fiber.Ctx) error {
	m, err := s.owned(c)
	if err != nil {
		return err
	}
	ranges := map[string]struct{ window, bucket time.Duration }{
		"24h": {24 * time.Hour, 5 * time.Minute},
		"7d":  {7 * 24 * time.Hour, time.Hour},
		"30d": {30 * 24 * time.Hour, 6 * time.Hour},
	}
	r, ok := ranges[c.Query("range", "24h")]
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "Rentang tidak dikenal")
	}
	rows, err := s.db.Query(c.Context(),
		`SELECT to_timestamp(floor(extract(epoch FROM at) / $3) * $3) AS t,
		   round(avg(ms) FILTER (WHERE ok))::int, count(*)::int, (count(*) FILTER (WHERE NOT ok))::int
		 FROM checks WHERE monitor_id = $1 AND at > now() - make_interval(secs => $2)
		 GROUP BY t ORDER BY t`,
		m.ID, r.window.Seconds(), r.bucket.Seconds())
	if err != nil {
		return err
	}
	type point struct {
		At     time.Time `json:"at"`
		MS     *int      `json:"ms"`
		Checks int       `json:"checks"`
		Failed int       `json:"failed"`
	}
	points, err := pgx.CollectRows(rows, pgx.RowToStructByPos[point])
	if err != nil {
		return err
	}
	if points == nil {
		points = []point{}
	}
	return c.JSON(fiber.Map{"bucket": r.bucket.Seconds(), "points": points})
}

func (s *server) listIncidents(c *fiber.Ctx) error {
	m, err := s.owned(c)
	if err != nil {
		return err
	}
	rows, err := s.db.Query(c.Context(),
		`SELECT id, started, ended, reason FROM incidents WHERE monitor_id = $1 ORDER BY started DESC LIMIT 50`, m.ID)
	if err != nil {
		return err
	}
	type incident struct {
		ID      int64      `json:"id"`
		Started time.Time  `json:"started"`
		Ended   *time.Time `json:"ended"`
		Reason  string     `json:"reason"`
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[incident])
	if err != nil {
		return err
	}
	if list == nil {
		list = []incident{}
	}
	return c.JSON(list)
}

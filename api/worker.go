package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
)

// Checks running at once, so that many monitors due together do not open
// hundreds of connections.
const parallel = 16

var slots = make(chan struct{}, parallel)

// run checks every monitor when it is due until ctx ends, and once an hour
// drops the checks older than a month.
func (s *server) run(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	s.cleanup(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			// A slow check must not hold up the next round; claiming keeps
			// two rounds from taking the same monitor.
			go s.runDue(ctx)
		case <-cleanup.C:
			s.cleanup(ctx)
		}
	}
}

// runDue checks the monitors that are due and returns when all are done.
func (s *server) runDue(ctx context.Context) {
	due, err := s.claimDue(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("claim: %v", err)
		}
		return
	}
	var wg sync.WaitGroup
	for _, m := range due {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			res, ok := s.evaluate(ctx, m)
			if !ok {
				return
			}
			if err := s.record(ctx, m.ID, res); err != nil && ctx.Err() == nil {
				log.Printf("record %d: %v", m.ID, err)
			}
		}()
	}
	wg.Wait()
}

// How often a heartbeat is looked at, so that a late signal is noticed soon
// after its deadline and not up to a whole wait later.
const heartbeatEvery = 30

// claimDue marks the monitors whose turn has come as taken and returns them.
func (s *server) claimDue(ctx context.Context) ([]*monitor, error) {
	rows, err := s.db.Query(ctx,
		`UPDATE monitors SET claimed_at = now()
		 WHERE id IN (
		   SELECT id FROM monitors
		   WHERE NOT paused AND (claimed_at IS NULL OR claimed_at + make_interval(secs =>
		     CASE WHEN kind = 'heartbeat' THEN least(interval_s, $1) ELSE interval_s END) <= now())
		   FOR UPDATE SKIP LOCKED)
		 RETURNING `+monitorColumns, heartbeatEvery)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToAddrOfStructByPos[monitor])
}

// evaluate checks a monitor. A heartbeat is only judged when its signal is
// late; its good results come in through beat.
func (s *server) evaluate(ctx context.Context, m *monitor) (result, bool) {
	if m.Kind != "heartbeat" {
		return probe(ctx, m), true
	}
	last := m.Since
	if m.Beat != nil {
		last = *m.Beat
	}
	wait := time.Duration(m.Interval) * time.Second
	if time.Since(last) < wait {
		return result{}, false
	}
	// Once down, missing the signal again is noted once per wait.
	if m.State == "down" && m.Checked != nil && time.Since(*m.Checked) < wait {
		return result{}, false
	}
	if m.Beat == nil {
		return failed("Belum ada sinyal sejak dipantau"), true
	}
	return failed("Tidak ada sinyal sejak " + clock(*m.Beat)), true
}

// record keeps a result and moves the monitor between up and down: down
// after enough failures in a row, counted from the first of them, and up
// again with the first good result.
func (s *server) record(ctx context.Context, id int64, res result) error {
	var user int64
	var note string
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var name, kind, target, state string
		var failCount, failures int
		var failSince *time.Time
		err := tx.QueryRow(ctx,
			`SELECT user_id, name, kind, target, state, fail_count, fail_since, failures
			 FROM monitors WHERE id = $1 FOR UPDATE`, id).
			Scan(&user, &name, &kind, &target, &state, &failCount, &failSince, &failures)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO checks (monitor_id, ok, ms, message) VALUES ($1, $2, $3, $4)`,
			id, res.OK, res.MS, res.Message); err != nil {
			return err
		}
		label := name
		if target != "" {
			label += " (" + target + ")"
		}

		if res.OK {
			if state == "down" {
				var started time.Time
				err := tx.QueryRow(ctx,
					`UPDATE incidents SET ended = now() WHERE monitor_id = $1 AND ended IS NULL RETURNING started`,
					id).Scan(&started)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if err == nil {
					note = fmt.Sprintf("Hidup lagi: %s\nMati selama %s.", label, duration(time.Since(started)))
				}
			}
			_, err := tx.Exec(ctx,
				`UPDATE monitors SET state = 'up', state_since = CASE WHEN state = 'up' THEN state_since ELSE now() END,
				   fail_count = 0, fail_since = NULL, checked_at = now(), last_ms = $2, message = $3
				 WHERE id = $1`, id, res.MS, res.Message)
			return err
		}

		failCount++
		// The time of this check, which the database also gave the check row.
		var since time.Time
		if failSince != nil {
			since = *failSince
		} else if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&since); err != nil {
			return err
		}
		if failCount >= failures && state != "down" {
			if _, err := tx.Exec(ctx, `INSERT INTO incidents (monitor_id, started, reason) VALUES ($1, $2, $3)`,
				id, since, res.Message); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE monitors SET state = 'down', state_since = $2 WHERE id = $1`,
				id, since); err != nil {
				return err
			}
			note = fmt.Sprintf("Mati: %s\n%s, sejak %s.", label, res.Message, clock(since))
		}
		_, err = tx.Exec(ctx,
			`UPDATE monitors SET fail_count = $2, fail_since = $3, checked_at = now(), last_ms = $4, message = $5
			 WHERE id = $1`, id, failCount, since, res.MS, res.Message)
		return err
	})
	if err != nil {
		return err
	}
	s.events.publish(user)
	if note != "" {
		s.send(note)
	}
	return nil
}

// send passes a message to Telegram in the background.
func (s *server) send(text string) {
	if s.notify == nil {
		return
	}
	s.sending.Add(1)
	go func() {
		defer s.sending.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := s.notify.send(ctx, text); err != nil {
			log.Printf("telegram: %v", err)
		}
	}()
}

// beat takes the signal of a heartbeat. Jobs call it with GET, POST or HEAD
// at the end of each run. A paused heartbeat answers too, so the job does
// not fail, but nothing is kept.
func (s *server) beat(c *fiber.Ctx) error {
	var id int64
	var paused bool
	err := s.db.QueryRow(c.Context(),
		`SELECT id, paused FROM monitors WHERE token = $1 AND kind = 'heartbeat'`,
		c.Params("token")).Scan(&id, &paused)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "Heartbeat tidak dikenal")
	}
	if err != nil {
		return err
	}
	if !paused {
		if _, err := s.db.Exec(c.Context(), `UPDATE monitors SET last_beat = now() WHERE id = $1`, id); err != nil {
			return err
		}
		if err := s.record(c.Context(), id, result{OK: true, Message: "Sinyal diterima"}); err != nil {
			return err
		}
	}
	return c.SendString("ok\n")
}

// cleanup drops what is too old to be shown.
func (s *server) cleanup(ctx context.Context) {
	if _, err := s.db.Exec(ctx, `DELETE FROM checks WHERE at < now() - interval '31 days'`); err != nil && ctx.Err() == nil {
		log.Printf("cleanup: %v", err)
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM incidents WHERE ended < now() - interval '400 days'`); err != nil && ctx.Err() == nil {
		log.Printf("cleanup: %v", err)
	}
}

// clock is a time as people read it here: "14:03", with the date when it
// was not today.
func clock(t time.Time) string {
	t = t.Local()
	now := time.Now().Local()
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	months := []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	return fmt.Sprintf("%d %s %s", t.Day(), months[t.Month()-1], t.Format("15:04"))
}

// duration is how long something took, to the minute: "4 menit",
// "1 jam 12 menit", "2 hari 3 jam".
func duration(d time.Duration) string {
	m := int(d.Minutes())
	switch {
	case m < 1:
		return "kurang dari 1 menit"
	case m < 60:
		return fmt.Sprintf("%d menit", m)
	case m < 24*60:
		if m%60 == 0 {
			return fmt.Sprintf("%d jam", m/60)
		}
		return fmt.Sprintf("%d jam %d menit", m/60, m%60)
	}
	h := m / 60
	if h%24 == 0 {
		return fmt.Sprintf("%d hari", h/24)
	}
	return fmt.Sprintf("%d hari %d jam", h/24, h%24)
}

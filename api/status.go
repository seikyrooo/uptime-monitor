package main

import (
	"time"

	"github.com/gofiber/fiber/v2"
)

// status is the public status page: the monitors marked public, with their
// state and the last 30 days, but not what they point at.
func (s *server) status(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT id, name, CASE WHEN paused THEN 'paused' ELSE state END, created_at, checked_at FROM monitors
		 WHERE public ORDER BY lower(name), id`)
	if err != nil {
		return err
	}
	type item struct {
		ID      int64      `json:"-"`
		Name    string     `json:"name"`
		State   string     `json:"state"`
		Created time.Time  `json:"-"`
		Checked *time.Time `json:"-"`
		Uptime  *float64   `json:"uptime"`
		Days    []day      `json:"days"`
	}
	var list []item
	for rows.Next() {
		var m item
		if err := rows.Scan(&m.ID, &m.Name, &m.State, &m.Created, &m.Checked); err != nil {
			return err
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	ids := make([]int64, len(list))
	for i, m := range list {
		ids[i] = m.ID
	}
	down := map[int64][]span{}
	if len(ids) > 0 {
		if down, err = s.downtime(c, ids, 30*24*time.Hour); err != nil {
			return err
		}
	}
	now := time.Now()
	for i := range list {
		m := &list[i]
		m.Days = daily(m.Created, now, 30, down[m.ID], time.Local)
		if m.Checked == nil {
			for j := range m.Days {
				m.Days[j].Uptime = nil
			}
			continue
		}
		m.Uptime = uptime(m.Created, now, 30*24*time.Hour, down[m.ID])
	}
	if list == nil {
		list = []item{}
	}
	c.Set(fiber.HeaderCacheControl, "no-cache")
	return c.JSON(fiber.Map{"monitors": list, "at": now})
}
